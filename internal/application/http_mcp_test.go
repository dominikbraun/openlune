package application_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/verification"
)

const httpManifest = `version: "0.1"
mcp:
  remote:
    transport: http
    url: https://mcp.example.invalid/mcp
`

func TestHTTPMCPApplyShareUpdateAndVerifyWithoutLauncherOrConnection(t *testing.T) {
	for _, first := range []client.ID{client.Copilot, client.ClaudeCode} {
		t.Run(string(first), func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/manifest.yaml", []byte(httpManifest))
			write(t, root, ".mcp.json", []byte(`{"custom":true,"mcpServers":{"unrelated":{"command":"keep"}}}`))
			planner := planner(t) // No OpenLune executable or remote credentials.
			service := application.Service{
				Planner: planner,
				ProvisionerFor: func(string) (application.Provisioner, error) {
					t.Fatal("HTTP server requested installation")
					return nil, nil
				},
			}
			second := client.ClaudeCode
			if first == second {
				second = client.Copilot
			}

			before := fileMetadata(t, root)
			preview := plan(t, planner, root, first)
			if len(preview.MCP.Servers) != 1 || preview.MCP.Servers[0].Status != mcp.HTTP || preview.MCP.LaunchFile != nil {
				t.Fatalf("HTTP plan prepared a local launch: %#v", preview.MCP)
			}

			assertMetadata(t, before, fileMetadata(t, root))
			firstWrites, secondWrites := 1, 1
			if first == client.Copilot {
				firstWrites, secondWrites = 2, 0
			}
			if result, err := service.Apply(ctx, request(root, first)); err != nil || result.Changed != firstWrites || result.Installed != 0 || result.Initialized != 0 {
				t.Fatalf("HTTP apply: %#v %v", result, err)
			}

			for _, path := range []string{mcp.LaunchPath, ".openlune/provision"} {
				if _, err := os.Lstat(filepath.Join(root, path)); !os.IsNotExist(err) {
					t.Fatalf("HTTP apply created %s: %v", path, err)
				}
			}

			native := read(t, root, ".mcp.json")
			if !bytes.Contains(native, []byte(`"url": "https://mcp.example.invalid/mcp"`)) || !bytes.Contains(native, []byte(`"unrelated"`)) || !bytes.Contains(native, []byte(`"custom": true`)) {
				t.Fatalf("HTTP native configuration lost content: %s", native)
			}

			if result, err := service.Apply(ctx, request(root, second)); err != nil || result.Changed != secondWrites || !bytes.Equal(native, read(t, root, ".mcp.json")) {
				t.Fatalf("second client failed to share HTTP entry: %#v %v", result, err)
			}

			write(t, root, "openlune/manifest.yaml", []byte(strings.ReplaceAll(httpManifest, ".invalid/mcp", ".invalid/updated")))
			if result, err := service.Apply(ctx, request(root, first)); err != nil || result.Changed != firstWrites {
				t.Fatalf("shared HTTP URL update: %#v %v", result, err)
			}

			if result, err := service.Apply(ctx, request(root, second)); err != nil || result.Changed != secondWrites {
				t.Fatalf("client-specific HTTP update: %#v %v", result, err)
			}

			before = fileMetadata(t, root)
			for _, id := range []client.ID{first, second} {
				if result, err := service.Apply(ctx, request(root, id)); err != nil || result.Changed != 0 || result.OwnershipChanged {
					t.Fatalf("repeat HTTP apply: %#v %v", result, err)
				}

				verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
					RepositoryRoot: root,
					Client:         id,
				})
				if err != nil || len(verified.Findings) != 0 {
					t.Fatalf("offline HTTP verify: %#v %v", verified, err)
				}
			}

			assertMetadata(t, before, fileMetadata(t, root))
			write(t, root, ".mcp.json", bytes.ReplaceAll(read(t, root, ".mcp.json"), []byte("/updated"), []byte("/local-edit")))
			before = fileMetadata(t, root)
			if _, err := service.Apply(ctx, request(root, first)); err == nil || !strings.Contains(err.Error(), "locally modified") {
				t.Fatalf("edited HTTP URL was overwritten: %v", err)
			}

			assertMetadata(t, before, fileMetadata(t, root))
		})
	}
}

func TestHTTPMCPRejectsUnownedEntriesAndConflictingClients(t *testing.T) {
	for _, conflict := range []string{"unowned", "other client"} {
		t.Run(conflict, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/manifest.yaml", []byte(httpManifest))
			service := application.Service{Planner: planner(t)}
			if conflict == "unowned" {
				write(t, root, ".mcp.json", []byte(`{"mcpServers":{"remote":{"type":"http","url":"https://mcp.example.invalid/mcp","tools":["*"]}}}`))
			} else {
				if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
					t.Fatal(err)
				}

				write(t, root, "openlune/other.yaml", []byte(strings.ReplaceAll(httpManifest, ".invalid/mcp", ".invalid/different")))
			}

			req := request(root, client.ClaudeCode)
			if conflict == "other client" {
				req.ManifestPath = "openlune/other.yaml"
			}

			before := fileMetadata(t, root)
			if _, err := service.Apply(ctx, req); err == nil || !strings.Contains(err.Error(), ".mcp.json") {
				t.Fatalf("HTTP ownership conflict was ignored: %v", err)
			}

			assertMetadata(t, before, fileMetadata(t, root))
		})
	}
}

// Copilot enforces an HTTP server's tool list, and Claude Code skips an entry
// that carries one. Neither client may replace the other's entry.
func TestHTTPMCPRestrictedExposureIsNotSharedWithClaudeCode(t *testing.T) {
	for _, first := range []client.ID{client.Copilot, client.ClaudeCode} {
		t.Run(string(first), func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/manifest.yaml", []byte(httpManifest+"    tools: [lookup]\n"))
			service := application.Service{Planner: planner(t)}
			second := client.ClaudeCode
			if first == second {
				second = client.Copilot
			}

			if _, err := service.Apply(ctx, request(root, first)); err != nil {
				t.Fatal(err)
			}

			if native := read(t, root, ".mcp.json"); bytes.Contains(native, []byte(`"lookup"`)) != (first == client.Copilot) {
				t.Fatalf("restricted HTTP entry for %s: %s", first, native)
			}

			// Entries that also differ for another reason get no tools advice.
			write(t, root, "openlune/other-url.yaml", []byte(strings.ReplaceAll(httpManifest, ".invalid/mcp", ".invalid/different")+"    tools: [lookup]\n"))
			otherURL := request(root, second)
			otherURL.ManifestPath = "openlune/other-url.yaml"
			before := fileMetadata(t, root)

			if _, err := service.Apply(ctx, otherURL); err == nil || !strings.Contains(err.Error(), "align their manifests") || strings.Contains(err.Error(), "tools restriction") {
				t.Fatalf("conflict over differing URLs: %v", err)
			}

			if _, err := service.Apply(ctx, request(root, second)); err == nil || !strings.Contains(err.Error(), "shared output conflict at .mcp.json") || !strings.Contains(err.Error(), "MCP server remote") || !strings.Contains(err.Error(), "--manifest") {
				t.Fatalf("restricted HTTP entry was shared, or its conflict names no way out: %v", err)
			}

			assertMetadata(t, before, fileMetadata(t, root))

			// The other way out the conflict names keeps Copilot's restriction.
			write(t, root, "openlune/without-remote.yaml", []byte("version: \"0.1\"\n"))
			withoutRemote := request(root, client.ClaudeCode)
			withoutRemote.ManifestPath = "openlune/without-remote.yaml"

			for _, req := range []application.Request{withoutRemote, request(root, client.Copilot)} {
				if _, err := service.Apply(ctx, req); err != nil {
					t.Fatalf("apply %s after the conflict: %v", req.Client, err)
				}
			}

			if native := read(t, root, ".mcp.json"); !bytes.Contains(native, []byte(`"lookup"`)) {
				t.Fatalf("Copilot's restriction was lost: %s", native)
			}
		})
	}
}

func TestMCPTransportChangesRemoveAndRestoreSavedLaunches(t *testing.T) {
	for _, mixed := range []bool{false, true} {
		t.Run(fmt.Sprintf("mixed=%t", mixed), func(t *testing.T) {
			root, planner := mcpFixture(t, httpManifest)
			root, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}

			stdioManifest := fmt.Sprintf("version: '0.1'\nmcp:\n  remote:\n    transport: stdio\n    command: %q\n", planner.Executable)
			remoteManifest := httpManifest
			if mixed {
				local := fmt.Sprintf("  local:\n    transport: stdio\n    command: %q\n", planner.Executable)
				stdioManifest += local
				remoteManifest += local
			}

			service := application.Service{Planner: planner}
			for _, content := range []string{stdioManifest, remoteManifest, stdioManifest} {
				write(t, root, "openlune/manifest.yaml", []byte(content))
				service.Planner.Executable = planner.Executable
				if content == remoteManifest && !mixed {
					service.Planner.Executable = "" // HTTP transition needs no launcher.
				}

				for _, id := range []client.ID{client.Copilot, client.ClaudeCode} {
					if _, err := service.Apply(ctx, request(root, id)); err != nil {
						t.Fatalf("transport change for %s: %v", id, err)
					}
				}

				// Launch settings without a stdio server are removed.
				launches, err := os.ReadFile(filepath.Join(root, mcp.LaunchPath))
				if os.IsNotExist(err) != (content == remoteManifest && !mixed) {
					t.Fatalf("launch settings after transport change: %v", err)
				}

				if bytes.Contains(launches, []byte(`"remote"`)) != (content == stdioManifest) || mixed && !bytes.Contains(launches, []byte(`"local"`)) {
					t.Fatalf("transport change lost or retained the wrong launch binding: %s", launches)
				}

				if content == remoteManifest {
					var output bytes.Buffer
					if err := (mcp.Runner{Secrets: &launchSecrets{}}).Run(ctx, root, "remote", nil, &output, &output); err == nil || !strings.Contains(err.Error(), "saved") || output.Len() != 0 {
						t.Fatalf("HTTP server retained a runnable stdio binding: %v %s", err, &output)
					}
				}

				before := fileMetadata(t, root)
				if result, err := service.Apply(ctx, request(root, client.Copilot)); err != nil || result.Changed != 0 || result.OwnershipChanged {
					t.Fatalf("transport change did not converge: %#v %v", result, err)
				}

				assertMetadata(t, before, fileMetadata(t, root))
			}
		})
	}
}
