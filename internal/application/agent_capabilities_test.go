package application_test

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"
	"go.yaml.in/yaml/v3"
)

func TestPortableAgentCapabilitiesWorkflow(t *testing.T) {
	const body = "---\nsource: literal\n---\nKeep ${NAME}, $(literal), and @guide.md unchanged.\n"

	for _, test := range []struct {
		client client.ID
		path   string
		model  string
		native string
	}{
		{
			client: client.Copilot,
			path:   ".github/agents/worker.agent.md",
			model:  "authored-model",
			native: "read",
		},
		{
			client: client.ClaudeCode,
			path:   ".claude/agents/worker.md",
			model:  "authored-model",
			native: "TaskStop",
		},
		{
			client: client.Antigravity,
			path:   ".agents/agents/worker.md",
			model:  "pro",
			native: "manage_task",
		},
	} {
		t.Run(string(test.client), func(t *testing.T) {
			root := t.TempDir()
			manifest := fmt.Sprintf(`version: '0.1'
agents:
  worker:
    name: authored-worker
    description: "Research, run commands, and delegate."
    instructions: worker.md
    capabilities: [files.write]
    clients:
      %s:
        capabilities: [web.fetch, web.search, shell.exec, agents.delegate]
        nativeTools: [%s]
        model: %s
`, test.client, test.native, test.model)
			write(t, root, "openlune/manifest.yaml", []byte(manifest))
			write(t, root, "openlune/worker.md", []byte(body))
			planner := planner(t)
			before := fileMetadata(t, root)
			planned := plan(t, planner, root, test.client)
			assertMetadata(t, before, fileMetadata(t, root))

			agent := planned.Compilation.Agents["worker"]
			if len(agent.Capabilities.Requested) != 4 || slices.Contains(agent.Capabilities.Requested, "files.write") || !slices.Contains(agent.Tools, test.native) {
				t.Fatalf("client override or native addition lost: %#v", agent)
			}

			for _, message := range []string{"shell", "permissions", "sandbox", "profile"} {
				if !strings.Contains(strings.ToLower(strings.Join(agent.Capabilities.Disclosures, " ")), message) {
					t.Fatalf("plan omitted %q disclosure: %v", message, agent.Capabilities.Disclosures)
				}
			}

			service := application.Service{Planner: planner}
			result, err := service.Apply(ctx, request(root, test.client))
			if err != nil || result.Changed != 1 {
				t.Fatalf("apply: %#v, %v", result, err)
			}

			native := read(t, root, test.path)
			if len(planned.Compilation.Files) != 1 || !bytes.Equal(native, planned.Compilation.Files[0].Content) || !bytes.HasSuffix(native, []byte(body)) {
				t.Fatalf("applied profile differs from plan or authored content: %s", native)
			}

			var metadata struct {
				Name                     string
				Description              string
				Model                    string
				Tools                    []string
				ExcludeDefaultComponents bool  `yaml:"excludeDefaultComponents"`
				InheritMCP               *bool `yaml:"inheritMcp"`
			}
			frontmatter := strings.SplitN(string(native), "---", 3)[1]
			if err := yaml.Unmarshal([]byte(frontmatter), &metadata); err != nil {
				t.Fatal(err)
			}

			if metadata.Name != "authored-worker" || metadata.Description != "Research, run commands, and delegate." || metadata.Model != test.model || !reflect.DeepEqual(metadata.Tools, agent.Tools) {
				t.Fatalf("native profile lost settings: %#v", metadata)
			}

			if test.client == client.Antigravity && (!metadata.ExcludeDefaultComponents || metadata.InheritMCP == nil || *metadata.InheritMCP) {
				t.Fatalf("explicit tools inherited defaults or MCP: %#v", metadata)
			}

			before = fileMetadata(t, root)
			result, err = service.Apply(ctx, request(root, test.client))
			if err != nil || result != (application.Result{}) {
				t.Fatalf("unchanged apply: %#v, %v", result, err)
			}

			verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
				RepositoryRoot: root,
				Client:         test.client,
			})
			if err != nil || len(verified.Findings) != 0 {
				t.Fatalf("verify: %#v, %v", verified, err)
			}

			assertMetadata(t, before, fileMetadata(t, root))
		})
	}
}

func TestUnrepresentableAgentCapabilitiesFailBeforeEffects(t *testing.T) {
	for _, test := range []struct {
		client       client.ID
		capabilities string
		native       string
		message      string
	}{
		{
			client:       client.Copilot,
			capabilities: "web.search",
			message:      `native tool "web" requires [web.fetch web.search]`,
		},
		{
			client:       client.ClaudeCode,
			capabilities: "agents.delegate",
			native:       "Agent(worker)",
			message:      "remove",
		},
		{
			client:       client.ClaudeCode,
			capabilities: "shell.exec",
			native:       "Bash(npm *)",
			message:      "remove",
		},
		{
			client:       client.Codex,
			capabilities: "web.fetch, web.search, shell.exec, agents.delegate",
			message:      "inherit",
		},
		{
			client:       client.Cursor,
			capabilities: "web.fetch, web.search, shell.exec, agents.delegate",
			message:      "inherit",
		},
	} {
		t.Run(string(test.client)+"/"+test.capabilities, func(t *testing.T) {
			root := t.TempDir()
			manifest := fmt.Sprintf("version: '0.1'\nagents:\n  worker:\n    description: Work.\n    instructions: worker.md\n    capabilities: [%s]\n", test.capabilities)
			if test.native != "" {
				manifest += fmt.Sprintf("    clients:\n      %s:\n        nativeTools: [%q]\n", test.client, test.native)
			}

			write(t, root, "openlune/manifest.yaml", []byte(manifest))
			write(t, root, "openlune/worker.md", []byte("Work.\n"))
			planner := planner(t)
			service := application.Service{
				Planner: planner,
				ProvisionerFor: func(string) (application.Provisioner, error) {
					t.Fatal("invalid capabilities reached preparation")
					return nil, nil
				},
			}
			before := fileMetadata(t, root)

			for _, operation := range []string{"plan", "apply", "verify"} {
				var err error

				switch operation {
				case "plan":
					_, err = planner.Plan(ctx, planning.Request{
						RepositoryRoot: root,
						Client:         test.client,
					})
				case "apply":
					_, err = service.Apply(ctx, request(root, test.client))
				case "verify":
					_, err = (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
						RepositoryRoot: root,
						Client:         test.client,
					})
				}

				if err == nil || !strings.Contains(err.Error(), test.message) || !strings.Contains(err.Error(), "worker") || !strings.Contains(strings.ToLower(err.Error()), string(test.client)) {
					t.Fatalf("%s lacks capability/client/agent context: %v", operation, err)
				}

				assertMetadata(t, before, fileMetadata(t, root))
			}
		})
	}
}
