package application_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/verification"
)

func TestMCPEnvironmentSourcesResolveOnlyAtLaunch(t *testing.T) {
	requirePOSIXFixture(t, "server fixture requires a POSIX shell")

	const source = "OPENLUNE_TEST_LAUNCH_SOURCE"
	const secondSource = "OPENLUNE_TEST_OTHER_LAUNCH_SOURCE"
	const secret = "credential-sentinel-${literal}; $(literal)"
	const serverBody = `#!/bin/sh
if [ "${1-}" = init ]; then
  test "${TOKEN+x}" != x || exit 31
  exit 0
fi
printf '%s\n' "${TOKEN-unset}" "$LITERAL"
exec /bin/cat
`

	for _, managed := range []bool{false, true} {
		t.Run(fmt.Sprintf("managed=%t", managed), func(t *testing.T) {
			t.Setenv(source, secret)
			t.Setenv(secondSource, "")
			t.Setenv("TOKEN", "")

			if err := os.Unsetenv("TOKEN"); err != nil {
				t.Fatal(err)
			}

			if err := os.Unsetenv(source); err != nil {
				t.Fatal(err)
			}

			manifestContent := `version: "0.1"
mcp:
  server:
    transport: stdio
    command: %s
    env: {LITERAL: 'env:foo'}
    envFrom: {TOKEN: "env:OPENLUNE_TEST_LAUNCH_SOURCE"}
    initialize:
      command: %s
      args: [init]
%s`
			root, planner := mcpFixture(t, "")
			command := filepath.Join(root, "server")
			install := ""

			if managed {
				command = "server"
				install = "    install: {tools: [{tool: fixture, version: candidate-channel}]}\n"
			} else {
				write(t, root, "server", []byte(serverBody))

				if err := os.Chmod(command, 0700); err != nil {
					t.Fatal(err)
				}
			}

			manifestContent = fmt.Sprintf(manifestContent, command, command, install)
			write(t, root, "openlune/manifest.yaml", []byte(manifestContent))
			script := strings.Replace(workflowMise, "printf '%s\\n' \"$LITERAL\" \"$PWD\"\nexec /bin/cat\n", strings.TrimPrefix(serverBody, "#!/bin/sh\n"), 1)
			provisioner, calls := workflowProvisioner(t, root, script)
			service := application.Service{
				Planner:        planner,
				ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
			}

			request := request(root, client.Copilot)
			request.Confirm = approved
			first, err := service.Apply(ctx, request)
			if err != nil || first.Initialized != 1 {
				t.Fatalf("apply without source = %#v, %v", first, err)
			}

			recordPath := plan(t, planner, root, client.Copilot).MCP.Servers[0].RecordPath
			root, err = filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}

			launchContent := read(t, root, mcp.LaunchPath)
			if !bytes.Contains(launchContent, []byte(`"TOKEN": [`)) || !bytes.Contains(launchContent, []byte(`"env:`+source+`"`)) || bytes.Contains(read(t, root, ".mcp.json"), []byte(source)) {
				t.Fatal("reference was not saved privately")
			}

			// Scalar and singleton declarations produce the same saved list.
			singletonManifest := strings.Replace(manifestContent, `TOKEN: "env:`+source+`"`, `TOKEN: ["env:`+source+`"]`, 1)
			write(t, root, "openlune/manifest.yaml", []byte(singletonManifest))
			beforeSingleton := fileMetadata(t, root)
			singleton, err := service.Apply(ctx, request)
			if err != nil || singleton != (application.Result{InitializationReused: 1}) {
				t.Fatalf("scalar to singleton apply = %#v / %v", singleton, err)
			}
			assertMetadata(t, beforeSingleton, fileMetadata(t, root))
			write(t, root, "openlune/manifest.yaml", []byte(manifestContent))

			beforeLaunch := fileMetadata(t, root)
			var output, errorOutput bytes.Buffer
			err = (mcp.Runner{Secrets: &launchSecrets{}}).Run(ctx, root, "server", nil, &output, &errorOutput)
			if err == nil || !strings.Contains(err.Error(), "server") || !strings.Contains(err.Error(), "TOKEN") || !strings.Contains(err.Error(), source) || output.Len() != 0 || errorOutput.Len() != 0 {
				t.Fatalf("missing source launch = %v, %q, %q", err, &output, &errorOutput)
			}

			for _, value := range []string{secret, "", "second credential"} {
				t.Setenv(source, value)
				output.Reset()
				if err := (mcp.Runner{Secrets: &launchSecrets{}}).Run(ctx, root, "server", strings.NewReader("protocol\n"), &output, &errorOutput); err != nil {
					t.Fatal(err)
				}

				if output.String() != value+"\nenv:foo\nprotocol\n" || errorOutput.Len() != 0 {
					t.Fatalf("launch environment/protocol changed: %q / %q", &output, &errorOutput)
				}
			}

			t.Setenv(source, "invalid-secret-\xff")
			output.Reset()
			err = (mcp.Runner{Secrets: &launchSecrets{}}).Run(ctx, root, "server", nil, &output, &errorOutput)
			if err == nil || strings.Contains(err.Error(), "invalid-secret") || !strings.Contains(err.Error(), source) || !strings.Contains(err.Error(), "TOKEN") || output.Len() != 0 {
				t.Fatalf("invalid source launch = %v / %q", err, &output)
			}

			assertMetadata(t, beforeLaunch, fileMetadata(t, root))

			if err := os.Unsetenv(source); err != nil {
				t.Fatal(err)
			}

			before := fileMetadata(t, root)
			repeat, err := service.Apply(ctx, request)
			if err != nil || repeat != (application.Result{InitializationReused: 1}) {
				t.Fatalf("unchanged apply without source = %#v / %v", repeat, err)
			}

			assertMetadata(t, before, fileMetadata(t, root))
			verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
				RepositoryRoot: root,
				Client:         client.Copilot,
			})
			if err != nil || len(verified.Findings) != 0 {
				t.Fatalf("verify without source = %#v / %v", verified, err)
			}

			// Both clients share the native entry without resolving a reference.
			request.Client = client.ClaudeCode
			if _, err := service.Apply(ctx, request); err != nil {
				t.Fatal(err)
			}

			t.Setenv(source, "first source")
			t.Setenv(secondSource, "second source")

			for _, change := range []struct {
				name        string
				declaration string
				expected    string
			}{
				{
					name:        "replace scalar",
					declaration: "    envFrom: {TOKEN: 'env:" + secondSource + "'}\n",
					expected:    "second source\nenv:foo\n",
				},
				{
					name:        "ordered list",
					declaration: "    envFrom: {TOKEN: ['env:" + source + "', 'env:" + secondSource + "']}\n",
					expected:    "first source\nenv:foo\n",
				},
				{
					name:        "reversed list",
					declaration: "    envFrom: {TOKEN: ['env:" + secondSource + "', 'env:" + source + "']}\n",
					expected:    "second source\nenv:foo\n",
				},
				{
					name:     "remove",
					expected: "unset\nenv:foo\n",
				},
			} {
				changedManifest := strings.Replace(manifestContent, "    envFrom: {TOKEN: \"env:"+source+"\"}\n", change.declaration, 1)

				write(t, root, "openlune/manifest.yaml", []byte(changedManifest))

				proposed := plan(t, planner, root, request.Client).MCP.Servers[0]
				if !proposed.LaunchChanged || proposed.Recipe != nil && proposed.Status == mcp.Install {
					t.Fatalf("reference change was not launch-only: %#v", proposed)
				}

				changed, err := service.Apply(ctx, request)
				if err != nil || changed.Installed != 0 || changed.Initialized != 0 {
					t.Fatalf("reference edit %s = %#v / %v", change.name, changed, err)
				}

				current := plan(t, planner, root, client.Copilot).MCP.Servers[0]
				if current.LaunchChanged || current.RecordPath != recordPath {
					t.Fatalf("reference edit did not converge or reused wrong install: %#v", current)
				}

				before := fileMetadata(t, root)
				repeated, err := service.Apply(ctx, request)
				if err != nil || repeated != (application.Result{InitializationReused: 1}) {
					t.Fatalf("reference edit repeat = %#v / %v", repeated, err)
				}

				assertMetadata(t, before, fileMetadata(t, root))
				output.Reset()
				if err := (mcp.Runner{Secrets: &launchSecrets{}}).Run(context.Background(), root, "server", nil, &output, &errorOutput); err != nil {
					t.Fatal(err)
				}

				if output.String() != change.expected {
					t.Fatalf("reference edit %s launch = %q", change.name, &output)
				}
			}

			if *calls != first.Installed {
				t.Fatalf("reference edits ran mise: calls=%d, installs=%d", *calls, first.Installed)
			}
		})
	}
}

func TestInstallEnvironmentResolvesOnlyForMiseInstall(t *testing.T) {
	requirePOSIXFixture(t, "mise fixture requires a POSIX shell")

	const source = "OPENLUNE_TEST_INSTALL_TOKEN"
	const sentinel = "install-credential-sentinel"
	t.Setenv(source, "")
	if err := os.Unsetenv(source); err != nil {
		t.Fatal(err)
	}

	manifestContent := `version: "0.1"
mcp:
  server:
    transport: stdio
    command: server
    install:
      tools: [{tool: fixture, version: candidate-channel}]
      env: {NPM_CONFIG_REGISTRY: https://npm.example.test}
      envFrom: {NPM_TOKEN: [env:` + source + `, secret:github-token]}
`
	// Install sees declared settings; discovery and the launched server do not.
	script := strings.Replace(workflowMise, "case \"$1\" in\n", `if [ "$1" = install ]; then
  test "${NPM_CONFIG_REGISTRY-}" = https://npm.example.test || exit 46
  test "${NPM_TOKEN-}" = `+sentinel+` || exit 47
else
  test "${NPM_TOKEN+x}${NPM_CONFIG_REGISTRY+x}" = "" || exit 48
fi
case "$1" in
`, 1)
	script = strings.Replace(script, `printf '%s\n' "$LITERAL" "$PWD"`, `printf '%s\n' "${NPM_TOKEN-unset}" "${NPM_CONFIG_REGISTRY-unset}"`, 1)
	root, planner := mcpFixture(t, manifestContent)
	provisioner, calls := workflowProvisioner(t, root, script)
	store := &launchSecrets{err: credentialstore.ErrNotFound}
	service := application.Service{
		Planner:        planner,
		ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
		Secrets:        store,
	}
	request := request(root, client.Copilot)

	_, err := service.Apply(ctx, request)
	if err == nil || *calls != 0 {
		t.Fatalf("missing install reference ran mise: %v (acquisitions %d)", err, *calls)
	}

	for _, want := range []string{"server", "NPM_TOKEN", "env:" + source, "openlune apply", `openlune secret set "github-token"`} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("missing install reference error omits %q: %v", want, err)
		}
	}

	if _, err := os.Lstat(filepath.Join(root, mcp.LaunchPath)); !os.IsNotExist(err) {
		t.Fatalf("failed resolution published launches: %v", err)
	}

	store.value, store.err = sentinel, nil
	if first, err := service.Apply(ctx, request); err != nil || first.Installed != 1 {
		t.Fatalf("apply with install credential = %#v / %v", first, err)
	}

	recordPath := plan(t, planner, root, client.Copilot).MCP.Servers[0].RecordPath
	if planned := plan(t, planner, root, client.Copilot); strings.Contains(fmt.Sprintf("%#v", planned), sentinel) {
		t.Fatal("resolved install value reached the plan")
	}

	err = filepath.WalkDir(root, func(name string, entry os.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}

		if content, err := os.ReadFile(name); err != nil || bytes.Contains(content, []byte(sentinel)) {
			t.Errorf("resolved install value saved in %s: %v", name, err)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	if err := (mcp.Runner{Secrets: store}).Run(ctx, root, "server", strings.NewReader("protocol\n"), &output, &output); err != nil || output.String() != "unset\nunset\nprotocol\n" {
		t.Fatalf("install environment reached the launch: %q / %v", &output, err)
	}

	// A rotated value and launch-only edits reuse the installation without resolving.
	store.value = "rotated"
	launchOnly := strings.Replace(manifestContent, "    install:\n", "    env: {MODE: launch-only}\n    install:\n", 1)
	for _, content := range []string{manifestContent, launchOnly} {
		write(t, root, "openlune/manifest.yaml", []byte(content))
		reads := store.reads
		if repeated, err := service.Apply(ctx, request); err != nil || repeated.Installed != 0 || store.reads != reads || *calls != 1 {
			t.Fatalf("unchanged installation inputs reinstalled: %#v / %v", repeated, err)
		}
	}

	store.value = sentinel
	write(t, root, "openlune/manifest.yaml", []byte(strings.Replace(launchOnly, "[env:"+source+", secret:github-token]", "secret:github-token", 1)))
	proposed := plan(t, planner, root, client.Copilot).MCP.Servers[0]
	if proposed.Status != mcp.Install || proposed.RecordPath == recordPath {
		t.Fatalf("reference change did not require reinstallation: %#v", proposed)
	}

	if changed, err := service.Apply(ctx, request); err != nil || changed.Installed != 1 || *calls != 2 {
		t.Fatalf("reference change apply = %#v / %v", changed, err)
	}
}

func TestUnresolvableInstallReferenceFailsBeforeAnyInstallation(t *testing.T) {
	requirePOSIXFixture(t, "mise fixture requires a POSIX shell")

	manifestContent := `version: "0.1"
mcp:
  alpha:
    transport: stdio
    command: server
    install: {tools: [{tool: fixture, version: candidate-channel}]}
  zeta:
    transport: stdio
    command: server
    install:
      tools: [{tool: fixture, version: candidate-channel}]
      envFrom: {NPM_TOKEN: secret:github-token}
`
	root, planner := mcpFixture(t, manifestContent)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner:        planner,
		ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
		Secrets:        &launchSecrets{err: credentialstore.ErrNotFound},
	}

	if servers := plan(t, planner, root, client.Copilot).MCP.Servers; servers[0].ID != "alpha" {
		t.Fatalf("installation order = %#v", servers)
	}

	_, err := service.Apply(ctx, request(root, client.Copilot))
	if err == nil || !strings.Contains(err.Error(), "zeta") || *calls != 0 {
		t.Fatalf("later missing install reference = %v (acquisitions %d)", err, *calls)
	}
}
