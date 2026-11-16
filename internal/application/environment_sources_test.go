package application_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"
)

func TestMCPEnvironmentSourcesResolveOnlyAtLaunch(t *testing.T) {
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

			request := request(root, client.CopilotCLI)
			request.Confirm = approved
			first, err := service.Apply(ctx, request)
			if err != nil || first.Initialized != 1 {
				t.Fatalf("apply without source = %#v, %v", first, err)
			}

			recordPath := plan(t, planner, root, client.CopilotCLI).MCP.Servers[0].RecordPath
			root, err = filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}

			launchContent := read(t, root, mcp.LaunchPath)
			if !bytes.Contains(launchContent, []byte(`"TOKEN": "env:`+source+`"`)) || bytes.Contains(read(t, root, ".mcp.json"), []byte(source)) {
				t.Fatal("reference was not saved privately")
			}

			// Singleton declarations reuse existing scalar saved records byte for byte.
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
			err = mcp.Run(ctx, root, "server", nil, &output, &errorOutput)
			if err == nil || !strings.Contains(err.Error(), "server") || !strings.Contains(err.Error(), "TOKEN") || !strings.Contains(err.Error(), source) || output.Len() != 0 || errorOutput.Len() != 0 {
				t.Fatalf("missing source launch = %v, %q, %q", err, &output, &errorOutput)
			}

			for _, value := range []string{secret, "", "second credential"} {
				t.Setenv(source, value)
				output.Reset()
				if err := mcp.Run(ctx, root, "server", strings.NewReader("protocol\n"), &output, &errorOutput); err != nil {
					t.Fatal(err)
				}

				if output.String() != value+"\nenv:foo\nprotocol\n" || errorOutput.Len() != 0 {
					t.Fatalf("launch environment/protocol changed: %q / %q", &output, &errorOutput)
				}
			}

			t.Setenv(source, "invalid-secret-\xff")
			output.Reset()
			err = mcp.Run(ctx, root, "server", nil, &output, &errorOutput)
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
				Client:         client.CopilotCLI,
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

				current := plan(t, planner, root, client.CopilotCLI).MCP.Servers[0]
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
				if err := mcp.Run(context.Background(), root, "server", nil, &output, &errorOutput); err != nil {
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

func TestEnvironmentSourcesPreserveLegacyManagedLaunchReuse(t *testing.T) {
	root, planner := mcpFixture(t, managedManifest)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner:        planner,
		ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
	}
	request := request(root, client.CopilotCLI)
	if _, err := service.Apply(ctx, request); err != nil {
		t.Fatal(err)
	}

	var saved struct {
		Version        int                       `json:"version"`
		RepositoryRoot string                    `json:"repositoryRoot"`
		Servers        map[string]map[string]any `json:"servers"`
	}
	if err := json.Unmarshal(read(t, root, mcp.LaunchPath), &saved); err != nil {
		t.Fatal(err)
	}

	binding := saved.Servers["managed"]
	delete(binding, "managed")
	content, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	// Recreate the legacy binding together with its original ownership hash.
	content = append(content, '\n')
	write(t, root, mcp.LaunchPath, content)
	var ownership planning.Ownership
	if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &ownership); err != nil {
		t.Fatal(err)
	}

	for index := range ownership.Records {
		if ownership.Records[index].Path == mcp.LaunchPath {
			ownership.Records[index].SHA256 = sha256.Sum256(content)
		}
	}

	ownershipContent, err := json.Marshal(ownership)
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, planning.OwnershipPath, ownershipContent)
	before := fileMetadata(t, root)
	if result, err := service.Apply(ctx, request); err != nil || result != (application.Result{}) {
		t.Fatalf("legacy launch apply = %#v / %v", result, err)
	}

	assertMetadata(t, before, fileMetadata(t, root))
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	if err := mcp.Run(ctx, root, "managed", nil, &output, &output); err != nil {
		t.Fatal(err)
	}

	changed := strings.Replace(managedManifest, "    args: [--stdio]", "    args: [--stdio]\n    envFrom: {TOKEN: \"env:OPENLUNE_LEGACY_SOURCE\"}", 1)
	write(t, root, "openlune/manifest.yaml", []byte(changed))
	if result, err := service.Apply(ctx, request); err != nil || result.Installed != 0 || *calls != 1 {
		t.Fatalf("legacy reference edit = %#v / %v", result, err)
	}

	if err := json.Unmarshal(read(t, root, mcp.LaunchPath), &saved); err != nil {
		t.Fatal(err)
	}

	binding = saved.Servers["managed"]
	if binding["managed"] == nil || binding["envFrom"] == nil {
		t.Fatal("reference edit did not save complete managed launch settings")
	}

	before = fileMetadata(t, root)
	if result, err := service.Apply(ctx, request); err != nil || result != (application.Result{}) {
		t.Fatalf("updated legacy launch repeat = %#v / %v", result, err)
	}

	assertMetadata(t, before, fileMetadata(t, root))
}
