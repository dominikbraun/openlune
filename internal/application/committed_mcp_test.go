package application_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"
)

const committedStdioManifest = `version: "0.1"
commit: [claude-code, copilot, codex]
mcp:
  tracker:
    transport: stdio
    command: openlune-test-command-not-on-this-machine
    args: [serve]
    env: {MODE: read-only}
    envFrom:
      TRACKER_TOKEN: secret:tracker-token
    install:
      tools:
        - tool: node
          version: "22"
    initialize:
      command: openlune-test-command-not-on-this-machine
      args: [setup]
`

func TestCommittedStdioServerInstallsAndInitializesNothing(t *testing.T) {
	root := t.TempDir()
	write(t, root, "openlune/manifest.yaml", []byte(committedStdioManifest))
	// No launcher: a committing repository's entries do not invoke OpenLune.
	service := planner(t)
	applier := application.Service{
		Planner: service,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			t.Fatal("apply asked for provisioning")

			return nil, nil
		},
	}

	reviewed := plan(t, service, root, "")
	if len(reviewed.MCP.Servers) != 1 {
		t.Fatalf("servers = %#v", reviewed.MCP.Servers)
	}

	if server := reviewed.MCP.Servers[0]; server.Status != mcp.Plain || server.Recipe != nil || server.Installation != nil || server.Initialization != nil || server.EnvironmentFrom != nil || server.Launch.Command != "openlune-test-command-not-on-this-machine" {
		t.Fatalf("plain server plan = %#v", server)
	}

	result, err := applier.Apply(ctx, request(root, ""))
	if err != nil {
		t.Fatal(err)
	}

	if result.Installed != 0 || result.Initialized != 0 {
		t.Fatalf("apply result = %#v", result)
	}

	for _, name := range []string{mcp.LaunchPath, ".openlune/initialization", ".openlune/provision"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("%s exists after a committing apply: %v", name, err)
		}
	}

	for _, name := range []string{".mcp.json", ".codex/config.toml"} {
		if content := read(t, root, name); !bytes.Contains(content, []byte("openlune-test-command-not-on-this-machine")) || bytes.Contains(content, []byte("--server")) {
			t.Fatalf("%s is not a plain entry: %s", name, content)
		}
	}

	if !bytes.Contains(read(t, root, ".mcp.json"), []byte(`"TRACKER_TOKEN": "${TRACKER_TOKEN}"`)) || !bytes.Contains(read(t, root, ".codex/config.toml"), []byte("env_vars = ['TRACKER_TOKEN']")) {
		t.Fatalf("variable references missing: %s %s", read(t, root, ".mcp.json"), read(t, root, ".codex/config.toml"))
	}

	// The client cannot start the command, but nothing is installed,
	// initialized or stored, so verify names nothing else.
	if findings := verifyFindings(t, service, root, ""); len(findings) != 1 || findings[0].Resource.ID != "tracker" || findings[0].Path != "" || findings[0].Remedy != verification.InstallCommand || !strings.Contains(findings[0].Message, `command "openlune-test-command-not-on-this-machine" was not found`) {
		t.Fatalf("verify: %#v", findings)
	}

	if again, err := applier.Apply(ctx, request(root, "")); err != nil || again.Changed != 0 || again.OwnershipChanged {
		t.Fatalf("unchanged apply: %#v %v", again, err)
	}
}

// Verify finds a plain entry's command by the rules external commands
// follow. A variable an entry reads in any client is a notice when verify's
// environment lacks it, since only the launching client's environment
// decides, and its value is never reported.
func TestVerifyOfAPlainStdioServer(t *testing.T) {
	const sentinel = "tracker-token-value-that-must-not-appear"

	for _, test := range []struct {
		name     string
		command  string
		location string
		set      []string
		findings int
		unset    []string
	}{
		{
			name:     "missing command",
			command:  "tracker-mcp.exe",
			findings: 1,
			unset:    []string{"API_KEY", "TRACKER_KEY", "TRACKER_TOKEN"},
		},
		{
			name:     "command on PATH",
			command:  "tracker-mcp.exe",
			location: "PATH",
			set:      []string{"API_KEY", "TRACKER_KEY", "TRACKER_TOKEN"},
		},
		{
			// Claude Code reads TRACKER_KEY for API_KEY; Codex reads API_KEY.
			name:     "command relative to the project root",
			command:  "./tools/tracker-mcp.exe",
			location: "tools",
			set:      []string{"TRACKER_KEY"},
			unset:    []string{"API_KEY", "TRACKER_TOKEN"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			bin := t.TempDir()
			t.Setenv("PATH", "")

			// TRACKER_TOKEN reads the variable of its own name, whatever its
			// secret: source.
			manifest := "version: \"0.1\"\ncommit: [claude-code, codex]\nmcp:\n  tracker:\n    transport: stdio\n    command: " + test.command + "\n    envFrom:\n      TRACKER_TOKEN: secret:tracker-token\n      API_KEY: [env:TRACKER_KEY, env:API_KEY]\n"
			write(t, root, "openlune/manifest.yaml", []byte(manifest))

			switch test.location {
			case "PATH":
				t.Setenv("PATH", bin)
				write(t, bin, "tracker-mcp.exe", []byte("#!/bin/sh\n"))
			case "tools":
				write(t, root, "tools/tracker-mcp.exe", []byte("#!/bin/sh\n"))
			}

			for _, directory := range []string{bin, filepath.Join(root, "tools")} {
				if err := os.Chmod(filepath.Join(directory, "tracker-mcp.exe"), 0700); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}

			for _, variable := range []string{"API_KEY", "TRACKER_KEY", "TRACKER_TOKEN"} {
				t.Setenv(variable, sentinel)

				if !slices.Contains(test.set, variable) {
					os.Unsetenv(variable)
				}
			}

			service := planner(t)
			if _, err := (application.Service{Planner: service}).Apply(ctx, request(root, "")); err != nil {
				t.Fatal(err)
			}

			verified, err := (verification.Service{Planner: service}).Verify(ctx, verification.Request{RepositoryRoot: root})
			if err != nil {
				t.Fatal(err)
			}

			if len(verified.Findings) != test.findings || strings.Contains(fmt.Sprintf("%#v", verified), sentinel) {
				t.Fatalf("verify = %#v / %#v", verified.Findings, verified.Notices)
			}

			var unset []string

			for _, notice := range verified.Notices {
				variable, _, found := strings.Cut(notice.Message, " is not set here")
				if notice.Resource.ID != "tracker" || !found {
					t.Fatalf("notice = %#v", notice)
				}

				unset = append(unset, strings.Trim(variable, `"`))
			}

			if !slices.Equal(unset, test.unset) {
				t.Fatalf("unset variables = %q, want %q", unset, test.unset)
			}
		})
	}
}

// A checkout set up before the manifest committed keeps launch settings and
// bindings. Plain entries release them, whether the client is listed or the
// contributor's own.
func TestCommitReleasesLaunchSettingsFromBefore(t *testing.T) {
	for _, test := range []struct {
		commit string
		client client.ID
	}{
		{
			commit: "[claude-code, grok-build]",
		},
		{
			commit: "[grok-build]",
			client: client.ClaudeCode,
		},
	} {
		t.Run(test.commit, func(t *testing.T) {
			root, service := mcpFixture(t, "version: '0.1'\n")
			launched := fmt.Sprintf("version: '0.1'\nmcp:\n  probe:\n    transport: stdio\n    command: %q\n", service.Executable)
			write(t, root, "openlune/manifest.yaml", []byte(launched))
			applier := application.Service{Planner: service}

			if _, err := applier.Apply(ctx, request(root, client.ClaudeCode)); err != nil {
				t.Fatal(err)
			}

			read(t, root, mcp.LaunchPath)
			write(t, root, "openlune/manifest.yaml", []byte(launched+"commit: "+test.commit+"\n"))
			command, _ := json.Marshal(service.Executable)
			service.Executable = ""

			release := plan(t, service, root, test.client)
			if !slices.ContainsFunc(release.Clients, func(setup planning.Result) bool {
				return slices.ContainsFunc(setup.Removed, func(output planning.RemovedOutput) bool { return output.Path == mcp.LaunchPath })
			}) {
				t.Fatalf("plan does not remove the launch settings: %#v", release.Clients)
			}

			if _, err := applier.Apply(ctx, request(root, test.client)); err != nil {
				t.Fatal(err)
			}

			if _, err := os.Stat(filepath.Join(root, mcp.LaunchPath)); !os.IsNotExist(err) {
				t.Fatalf("launch settings outlived the launcher: %v", err)
			}

			var output bytes.Buffer
			if err := (mcp.Runner{Secrets: &launchSecrets{}}).Run(ctx, root, "probe", nil, &output, &output); err == nil {
				t.Fatal("a plain server kept a runnable binding")
			}

			if entry := read(t, root, ".mcp.json"); bytes.Contains(entry, []byte("--server")) || !bytes.Contains(entry, append([]byte(`"command": `), command...)) {
				t.Fatalf("entry still launches through OpenLune: %s", entry)
			}

			if findings := verifyFindings(t, service, root, test.client); len(findings) != 0 {
				t.Fatalf("verify: %#v", findings)
			}

			if again, err := applier.Apply(ctx, request(root, test.client)); err != nil || again.Changed != 0 || again.OwnershipChanged {
				t.Fatalf("unchanged apply: %#v %v", again, err)
			}
		})
	}
}

// Adding commit drops the saved launches of the whole checkout. Clients set up
// before and left out of the run keep entries that start them, so the plan
// that drops them names those clients.
func TestCommitNamesClientsLeftWithoutTheirLaunches(t *testing.T) {
	root, service := mcpFixture(t, "version: '0.1'\n")
	launched := fmt.Sprintf("version: '0.1'\nmcp:\n  probe:\n    transport: stdio\n    command: %q\n", service.Executable)
	write(t, root, "openlune/manifest.yaml", []byte(launched))
	applier := application.Service{Planner: service}

	for _, id := range []client.ID{client.ClaudeCode, client.Codex, client.GrokBuild} {
		if _, err := applier.Apply(ctx, request(root, id)); err != nil {
			t.Fatal(err)
		}
	}

	write(t, root, "openlune/manifest.yaml", []byte(launched+"commit: [claude-code]\n"))
	service.Executable = ""

	unlaunched := func(reviewed planning.Result) []client.ID {
		var clients []client.ID

		for _, setup := range append([]planning.Result{reviewed}, reviewed.Clients...) {
			clients = append(clients, setup.Unlaunched...)
		}

		return clients
	}

	if clients := unlaunched(plan(t, service, root, client.Codex)); !slices.Equal(clients, []client.ID{client.GrokBuild}) {
		t.Fatalf("a run covering Codex names %v", clients)
	}

	if clients := unlaunched(plan(t, service, root, "")); !slices.Equal(clients, []client.ID{client.Codex, client.GrokBuild}) {
		t.Fatalf("a run covering Claude Code names %v", clients)
	}

	if _, err := applier.Apply(ctx, request(root, "")); err != nil {
		t.Fatal(err)
	}

	if clients := unlaunched(plan(t, service, root, "")); clients != nil {
		t.Fatalf("a plan that drops no launches names %v", clients)
	}
}

// Without commit, a plan that drops saved launches also names the clients
// set up before whose entries still start them.
func TestPlanNamesClientsLeftWithoutTheirLaunchesWithoutCommit(t *testing.T) {
	root, service := mcpFixture(t, "version: '0.1'\n")
	write(t, root, "openlune/manifest.yaml", []byte(fmt.Sprintf("version: '0.1'\nmcp:\n  probe:\n    transport: stdio\n    command: %q\n", service.Executable)))
	applier := application.Service{Planner: service}

	for _, id := range []client.ID{client.ClaudeCode, client.GrokBuild} {
		if _, err := applier.Apply(ctx, request(root, id)); err != nil {
			t.Fatal(err)
		}
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: '0.1'\nmcp:\n  probe:\n    transport: http\n    url: https://probe.example.invalid/mcp\n"))
	if unlaunched := plan(t, service, root, client.ClaudeCode).Unlaunched; !slices.Equal(unlaunched, []client.ID{client.GrokBuild}) {
		t.Fatalf("unlaunched = %v", unlaunched)
	}
}
