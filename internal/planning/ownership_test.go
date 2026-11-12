package planning

import (
	"encoding/json"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilotcli"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestOwnershipRejectsMalformedClientClaims(t *testing.T) {
	registry, err := adapter.NewRegistry(claudecode.Adapter{}, copilotcli.Adapter{})
	if err != nil {
		t.Fatal(err)
	}

	valid := Ownership{
		Version: 2,
		Clients: map[client.ID]AppliedClient{client.ClaudeCode: {ManifestPath: "openlune/manifest.yaml"}},
		Records: []Record{{
			Path:   "CLAUDE.md",
			Claims: map[client.ID]spec.Resource{client.ClaudeCode: {Kind: spec.InstructionsKind}},
		}},
	}
	for _, scenario := range []string{"valid", "version", "manifest-path", "unknown-client", "no-claims", "missing-client", "wrong-client-path", "duplicate", "partial-entry", "resource"} {
		t.Run(scenario, func(t *testing.T) {
			ownership := valid.clone()
			switch scenario {
			case "version":
				ownership.Version = 0
			case "manifest-path":
				ownership.Clients[client.ClaudeCode] = AppliedClient{ManifestPath: "../outside.yaml"}
			case "unknown-client":
				ownership.Clients["unknown"] = AppliedClient{ManifestPath: "openlune/manifest.yaml"}
			case "no-claims":
				ownership.Records[0].Claims = nil
			case "missing-client":
				ownership.Records[0].Claims[client.CopilotCLI] = spec.Resource{Kind: spec.InstructionsKind}
			case "wrong-client-path":
				ownership.Clients[client.CopilotCLI] = AppliedClient{ManifestPath: "openlune/manifest.yaml"}
				ownership.Records[0].Claims[client.CopilotCLI] = spec.Resource{Kind: spec.InstructionsKind}
			case "duplicate":
				ownership.Records = append(ownership.Records, ownership.Records[0])
			case "partial-entry":
				ownership.Records[0].Object = "mcpServers"
			case "resource":
				ownership.Records[0].Claims[client.ClaudeCode] = spec.Resource{
					Kind: spec.InstructionsKind,
					ID:   "invalid-singleton",
				}
			}

			content, err := json.Marshal(ownership)
			if err != nil {
				t.Fatal(err)
			}

			_, legacy, err := decodeOwnership(state.Snapshot{
				Exists:  true,
				Content: content,
			}, registry)
			if (err == nil) != (scenario == "valid") || legacy {
				t.Fatalf("ownership %s: legacy=%v, error=%v", scenario, legacy, err)
			}
		})
	}
}
