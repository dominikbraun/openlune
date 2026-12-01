package application_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"

	"github.com/pelletier/go-toml/v2"
)

func TestCodexMCPNamesValidateBeforePublication(t *testing.T) {
	for _, transport := range []string{"stdio", "http"} {
		t.Run(transport, func(t *testing.T) {
			root, planner := mcpFixture(t, "")
			manifest := "version: '0.1'\nmcp:\n  probe:\n    name: 'Team search'\n    transport: " + transport + "\n"
			if transport == "stdio" {
				manifest += "    command: " + strconv.Quote(planner.Executable) + "\n"
			} else {
				manifest += "    url: https://example.invalid/mcp\n"
			}

			write(t, root, "openlune/manifest.yaml", []byte(manifest))
			write(t, root, ".codex/config.toml", []byte("model = 'local-model'\n"))
			service := application.Service{Planner: planner}
			before := treeSnapshot(t, root)

			for _, operation := range []string{"plan", "apply", "verify"} {
				var err error
				switch operation {
				case "plan":
					_, err = planner.Plan(ctx, planning.Request{
						RepositoryRoot: root,
						Client:         client.Codex,
					})
				case "apply":
					_, err = service.Apply(ctx, request(root, client.Codex))
				case "verify":
					_, err = (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
						RepositoryRoot: root,
						Client:         client.Codex,
					})
				}

				if err == nil || !strings.Contains(err.Error(), `Codex MCP server "probe" name "Team search"`) || !sameSnapshot(before, treeSnapshot(t, root)) {
					t.Fatalf("%s accepted the invalid native name or changed files: %v", operation, err)
				}
			}

			const validName = ":@/.-Team_Search9"
			write(t, root, "openlune/manifest.yaml", []byte(strings.Replace(manifest, "Team search", validName, 1)))
			if _, err := service.Apply(ctx, request(root, client.Codex)); err != nil {
				t.Fatal(err)
			}

			var native struct {
				Model   string
				Servers map[string]map[string]any `toml:"mcp_servers"`
			}
			if err := toml.Unmarshal(read(t, root, ".codex/config.toml"), &native); err != nil {
				t.Fatal(err)
			}

			if _, found := native.Servers[validName]; !found || len(native.Servers) != 1 || native.Model != "local-model" {
				t.Fatalf("native name or unrelated settings changed during publication: %#v", native)
			}
		})
	}
}

func TestAntigravityPlanAndApplyReadFindSearch(t *testing.T) {
	root := t.TempDir()
	write(t, root, "openlune/manifest.yaml", []byte("version: '0.1'\nagents:\n  reviewer:\n    description: Review changes.\n    instructions: reviewer.md\n    capabilities: [files.read, files.find, files.search]\n"))
	write(t, root, "openlune/reviewer.md", []byte("Review without modifying files.\n"))
	planner := planner(t)
	before := treeSnapshot(t, root)
	planned := plan(t, planner, root, client.Antigravity)
	want := []string{"view_file", "list_dir", "find_by_name", "grep_search"}
	if !slices.Equal(planned.Compilation.Agents["reviewer"].Tools, want) || !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("plan changed files or lost the requested read/find/search tools")
	}

	service := application.Service{Planner: planner}
	if result, err := service.Apply(ctx, request(root, client.Antigravity)); err != nil || result.Changed != 1 {
		t.Fatalf("apply read/find/search agent: %#v, %v", result, err)
	}

	native := read(t, root, ".agents/agents/reviewer.md")
	if len(planned.Compilation.Files) != 1 || !bytes.Equal(native, planned.Compilation.Files[0].Content) || !bytes.Contains(native, []byte("tools: [\"view_file\",\"list_dir\",\"find_by_name\",\"grep_search\"]\nexcludeDefaultComponents: true\ninheritMcp: false\n")) {
		t.Fatalf("applied profile changed the planned tool selection or inherited defaults: %s", native)
	}
}

func TestExpandedClientsReuseManagedLaunchAndInitialization(t *testing.T) {
	t.Parallel()

	manifest := strings.Replace(managedManifest, "    install:", "    envFrom: {TOKEN: [\"env:OPENLUNE_UNUSED_SOURCE\", \"secret:unused-token\"]}\n    initialize:\n      command: server\n      args: [--initialize]\n    install:", 1)
	root, planner := mcpFixture(t, manifest)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner:        planner,
		ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
	}
	clients := []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.Antigravity, client.GrokBuild}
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

	var native struct {
		Servers map[string]struct {
			EnvironmentSources []string `toml:"env_vars"`
		} `toml:"mcp_servers"`
	}
	if err := toml.Unmarshal(read(t, root, ".codex/config.toml"), &native); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(native.Servers["managed"].EnvironmentSources, []string{"OPENLUNE_UNUSED_SOURCE"}) {
		t.Fatalf("Codex did not forward the declared launch environment source: %#v", native.Servers)
	}

	before := treeSnapshot(t, root)
	for _, id := range clients {
		result, err := service.Apply(ctx, request(root, id))
		if err != nil || result.Changed != 0 || result.OwnershipChanged || result.Initialized != 0 {
			t.Fatalf("%s unchanged apply: %#v, %v", id, result, err)
		}

		verified, err := (verification.Service{
			Planner: planner,
			Secrets: &launchSecrets{},
		}).Verify(ctx, verification.Request{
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

	if _, err := os.Stat(filepath.Join(root, mcp.LaunchPath)); !os.IsNotExist(err) {
		t.Fatal("HTTP transition kept launch settings no client uses", err)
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

	for _, id := range []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.Antigravity, client.GrokBuild} {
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

func TestAntigravityAndCodexShareInstructionsAndSkills(t *testing.T) {
	requirePOSIXFixture(t, "shared skill agreement includes POSIX execute bits")

	const instructions = "---\nsource: literal\n---\nKeep ${NAME}, $(literal), and @guide.md unchanged.\n"
	const skill = "---\nname: review\ndescription: Review changes.\n---\nUse ${LITERAL} and @reference.md literally.\n"
	const script = "#!/bin/sh\nprintf '%s\\n' '${LITERAL}; $(literal)'\n"
	const manifest = "version: '0.1'\ninstructions: {project: {source: instructions.md}}\nskills:\n  review: {source: skills/review}\n"

	for _, first := range []client.ID{client.Codex, client.Antigravity} {
		t.Run(string(first), func(t *testing.T) {
			root := t.TempDir()
			for _, directory := range []string{"openlune", "other"} {
				write(t, root, directory+"/manifest.yaml", []byte(manifest))
				write(t, root, directory+"/instructions.md", []byte(instructions))
				write(t, root, directory+"/skills/review/SKILL.md", []byte(skill))
				write(t, root, directory+"/skills/review/check.sh", []byte(script))
				if err := os.Chmod(root+"/"+directory+"/skills/review/check.sh", 0755); err != nil {
					t.Fatal(err)
				}
			}

			planner := planner(t)
			service := application.Service{Planner: planner}
			firstRequest := request(root, first)
			second := client.Antigravity
			if first == second {
				second = client.Codex
			}

			secondRequest := request(root, second)
			secondRequest.ManifestPath = "other/manifest.yaml"
			if _, err := service.Apply(ctx, firstRequest); err != nil {
				t.Fatal(err)
			}

			before := fileMetadata(t, root)
			result, err := service.Apply(ctx, secondRequest)
			if err != nil || result.Changed != 0 || !result.OwnershipChanged {
				t.Fatalf("shared native files were duplicated or rejected: %#v, %v", result, err)
			}

			after := fileMetadata(t, root)
			for _, name := range []string{"AGENTS.md", ".agents/skills/review/SKILL.md", ".agents/skills/review/check.sh"} {
				if before[filepath.Join(root, name)] != after[filepath.Join(root, name)] {
					t.Fatalf("second client rewrote %s", name)
				}
			}

			if string(read(t, root, "AGENTS.md")) != instructions || string(read(t, root, ".agents/skills/review/SKILL.md")) != skill || string(read(t, root, ".agents/skills/review/check.sh")) != script {
				t.Fatal("shared outputs changed literal source bytes")
			}

			shared := plan(t, planner, root, second)
			for _, record := range shared.NextOwnership.Records {
				if len(record.Claims) != 2 {
					t.Fatalf("shared output lost a client claim: %#v", record)
				}
			}

			before = fileMetadata(t, root)
			for _, req := range []application.Request{firstRequest, secondRequest} {
				result, err := service.Apply(ctx, req)
				if err != nil || result.Changed != 0 || result.OwnershipChanged {
					t.Fatalf("unchanged shared apply: %#v, %v", result, err)
				}
			}

			assertMetadata(t, before, fileMetadata(t, root))
			for _, conflict := range []string{"instructions", "skill bytes", "skill execute"} {
				switch conflict {
				case "instructions":
					write(t, root, "other/instructions.md", []byte("Different instructions.\n"))
				case "skill bytes":
					write(t, root, "other/skills/review/check.sh", []byte("Different supporting bytes.\n"))
				case "skill execute":
					if err := os.Chmod(root+"/other/skills/review/check.sh", 0644); err != nil {
						t.Fatal(err)
					}
				}

				beforeConflict := treeSnapshot(t, root)
				if _, err := service.Apply(ctx, secondRequest); err == nil || !strings.Contains(err.Error(), "shared output conflict") {
					t.Fatalf("accepted conflicting %s: %v", conflict, err)
				}

				if !sameSnapshot(beforeConflict, treeSnapshot(t, root)) {
					t.Fatalf("conflicting %s changed files", conflict)
				}

				write(t, root, "other/instructions.md", []byte(instructions))
				write(t, root, "other/skills/review/check.sh", []byte(script))
				if err := os.Chmod(root+"/other/skills/review/check.sh", 0755); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
