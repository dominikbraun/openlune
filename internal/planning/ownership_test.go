package planning

import (
	"encoding/json"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestOwnershipRejectsMalformedClientClaims(t *testing.T) {
	registry, err := adapter.NewRegistry(claudecode.Adapter{}, copilot.Adapter{})
	if err != nil {
		t.Fatal(err)
	}

	valid := Ownership{
		Version: 2,
		Clients: map[client.ID]AppliedClient{client.ClaudeCode: {ManifestPath: "openlune/manifest.yaml"}},
		Records: []Record{{
			Path: "CLAUDE.md",
			Claims: map[client.ID]spec.Resource{client.ClaudeCode: {
				Kind: spec.InstructionsKind,
				ID:   "project",
			}},
		}},
	}
	for _, scenario := range []string{"valid", "version", "manifest-path", "unknown-client", "unknown-old-client", "unknown-gemini-client", "no-claims", "missing-client", "wrong-client-path", "duplicate", "partial-entry", "resource"} {
		t.Run(scenario, func(t *testing.T) {
			ownership := valid.clone()
			switch scenario {
			case "version":
				ownership.Version = 0
			case "manifest-path":
				ownership.Clients[client.ClaudeCode] = AppliedClient{ManifestPath: "../outside.yaml"}
			case "unknown-client":
				ownership.Clients["unknown"] = AppliedClient{ManifestPath: "openlune/manifest.yaml"}
			case "unknown-old-client":
				ownership.Clients["copilot-cli"] = AppliedClient{ManifestPath: "openlune/manifest.yaml"}
			case "unknown-gemini-client":
				ownership.Clients["gemini-cli"] = AppliedClient{ManifestPath: "openlune/manifest.yaml"}
			case "no-claims":
				ownership.Records[0].Claims = nil
			case "missing-client":
				ownership.Records[0].Claims[client.Copilot] = spec.Resource{
					Kind: spec.InstructionsKind,
					ID:   "project",
				}
			case "wrong-client-path":
				ownership.Clients[client.Copilot] = AppliedClient{ManifestPath: "openlune/manifest.yaml"}
				ownership.Records[0].Claims[client.Copilot] = spec.Resource{
					Kind: spec.InstructionsKind,
					ID:   "project",
				}
			case "duplicate":
				ownership.Records = append(ownership.Records, ownership.Records[0])
			case "partial-entry":
				ownership.Records[0].Object = "mcpServers"
			case "resource":
				ownership.Records[0].Claims[client.ClaudeCode] = spec.Resource{Kind: spec.InstructionsKind}
			}

			content, err := json.Marshal(ownership)
			if err != nil {
				t.Fatal(err)
			}

			_, err = decodeOwnership(state.Snapshot{
				Exists:  true,
				Content: content,
			}, registry)
			if (err == nil) != (scenario == "valid") {
				t.Fatalf("ownership %s: error=%v", scenario, err)
			}
		})
	}
}

func TestSkillOwnershipRequiresExecutableIntentAndMatchingID(t *testing.T) {
	registry, err := adapter.NewRegistry(copilot.Adapter{})
	if err != nil {
		t.Fatal(err)
	}

	executable := false
	valid := Ownership{
		Version: 2,
		Clients: map[client.ID]AppliedClient{client.Copilot: {ManifestPath: "openlune/manifest.yaml"}},
		Records: []Record{{
			Path:       ".github/skills/review/SKILL.md",
			Executable: &executable,
			Claims: map[client.ID]spec.Resource{client.Copilot: {
				Kind: spec.SkillKind,
				ID:   "review",
			}},
		}},
	}

	for _, scenario := range []string{"valid", "missing execute", "ordinary execute", "wrong ID", "invalid path"} {
		t.Run(scenario, func(t *testing.T) {
			ownership := valid.clone()

			switch scenario {
			case "missing execute":
				ownership.Records[0].Executable = nil
			case "ordinary execute":
				ownership.Records[0].Claims[client.Copilot] = spec.Resource{
					Kind: spec.InstructionsKind,
					ID:   "project",
				}
			case "wrong ID":
				ownership.Records[0].Claims[client.Copilot] = spec.Resource{
					Kind: spec.SkillKind,
					ID:   "other",
				}
			case "invalid path":
				ownership.Records[0].Path = ".github/skills/review/../SKILL.md"
			}

			content, err := json.Marshal(ownership)
			if err != nil {
				t.Fatal(err)
			}

			decoded, err := decodeOwnership(state.Snapshot{
				Exists:  true,
				Content: content,
			}, registry)
			if (err == nil) != (scenario == "valid") {
				t.Fatalf("skill ownership %s: %#v, %v", scenario, decoded, err)
			}
		})
	}

	copy := valid.clone()
	*copy.Records[0].Executable = true
	if *valid.Records[0].Executable {
		t.Fatal("ownership clone aliases executable intent")
	}
}
