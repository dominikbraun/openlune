package application_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/verification"
)

func TestExpandedClientsReuseManagedLaunchAndInitialization(t *testing.T) {
	manifest := strings.Replace(managedManifest, "    install:", "    envFrom: {TOKEN: [\"env:OPENLUNE_UNUSED_SOURCE\", \"secret:unused-token\"]}\n    initialize:\n      command: server\n      args: [--initialize]\n    install:", 1)
	root, planner := mcpFixture(t, manifest)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner:        planner,
		ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
	}
	clients := []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.GeminiCLI, client.Cursor}
	var launch []byte
	var installation string

	for index, id := range clients {
		result, err := service.Apply(ctx, request(root, id))
		if err != nil {
			t.Fatalf("%s apply: %v", id, err)
		}

		if index == 0 {
			if result.Installed != 1 || result.Initialized != 1 {
				t.Fatalf("first client did not prepare MCP: %#v", result)
			}
			launch = read(t, root, mcp.LaunchPath)
			installation = plan(t, planner, root, id).MCP.Servers[0].RecordPath
		} else if result.Installed != 0 || result.Initialized != 0 || result.InitializationReused != 1 || !bytes.Equal(launch, read(t, root, mcp.LaunchPath)) || plan(t, planner, root, id).MCP.Servers[0].RecordPath != installation {
			t.Fatalf("%s did not reuse preparation and saved launch: %#v", id, result)
		}
	}

	if *calls != 1 {
		t.Fatalf("client switching reacquired mise %d times", *calls)
	}

	before := treeSnapshot(t, root)
	for _, id := range clients {
		result, err := service.Apply(ctx, request(root, id))
		if err != nil || result.Changed != 0 || result.OwnershipChanged || result.Initialized != 0 {
			t.Fatalf("%s unchanged apply: %#v, %v", id, result, err)
		}

		verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
			RepositoryRoot: root,
			Client:         id,
		})
		if err != nil || len(verified.Findings) != 0 {
			t.Fatalf("%s verify: %#v, %v", id, verified, err)
		}
	}

	if !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("unchanged clients rewrote configuration")
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\nmcp:\n  managed:\n    transport: http\n    url: https://mcp.example.invalid/remote\n"))
	for _, id := range clients {
		if _, err := service.Apply(ctx, request(root, id)); err != nil {
			t.Fatalf("%s transport change: %v", id, err)
		}
	}

	if bytes.Contains(read(t, root, mcp.LaunchPath), []byte(`"managed"`)) {
		t.Fatal("HTTP transition retained obsolete stdio launch binding")
	}
	if _, err := os.Stat(installation); err != nil {
		t.Fatalf("HTTP transition discarded installed tools: %v", err)
	}
	if *calls != 1 {
		t.Fatal("HTTP transition requested package preparation")
	}
}

func TestAllClientsVerifyHTTPWithoutInstalledClientOrLauncher(t *testing.T) {
	t.Setenv("PATH", "")

	for _, id := range []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.GeminiCLI, client.Cursor} {
		t.Run(string(id), func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/manifest.yaml", []byte(httpManifest))
			planner := planner(t)
			service := application.Service{Planner: planner}
			if _, err := service.Apply(ctx, request(root, id)); err != nil {
				t.Fatal(err)
			}

			verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
				RepositoryRoot: root,
				Client:         id,
			})
			if err != nil || len(verified.Findings) != 0 {
				t.Fatalf("offline configuration verification required a client CLI: %#v, %v", verified, err)
			}
		})
	}
}
