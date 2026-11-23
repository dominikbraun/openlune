package adapter_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestHTTPHeadersRenderOneShareableEntryForCopilotAndClaudeCode(t *testing.T) {
	setup := spec.Setup{MCP: map[string]spec.MCPServer{"tracker": {
		Name:      "tracker",
		Transport: "http",
		URL:       "https://mcp.example.com/mcp",
		Headers:   map[string]string{"X-Workspace": "$acme {literal}"},
		HeadersFrom: map[string]spec.HeaderTemplate{
			"Authorization": {
				{Literal: "Bearer "},
				{Variable: "TRACKER_TOKEN"},
			},
			"X-Route": {
				{Variable: "REGION"},
				{Literal: "/"},
				{Variable: "TENANT"},
			},
		},
	}}}

	var shared []byte

	for _, implementation := range []adapter.Adapter{copilot.Adapter{}, claudecode.Adapter{}} {
		compiled, err := implementation.Compile(setup)
		if err != nil || compiled.Deviations != nil {
			t.Fatalf("%s: %#v %v", implementation.Definition().Client, compiled.Deviations, err)
		}

		for _, entry := range compiled.Entries {
			if shared == nil {
				shared = entry.Content
			}

			if !bytes.Equal(shared, entry.Content) {
				t.Fatalf("%s rendered a different entry at %s: %s != %s", implementation.Definition().Client, entry.Path, entry.Content, shared)
			}
		}

		disclosures := compiled.MCP["tracker"].Disclosures
		if len(disclosures) != 1 || !strings.Contains(disclosures[0], "REGION, TENANT, TRACKER_TOKEN") {
			t.Fatalf("%s did not name the variables once: %#v", implementation.Definition().Client, disclosures)
		}
	}

	var native struct {
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(shared, &native); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"X-Workspace":   "$acme {literal}",
		"Authorization": "Bearer ${TRACKER_TOKEN}",
		"X-Route":       "${REGION}/${TENANT}",
	}
	if !reflect.DeepEqual(native.Headers, want) {
		t.Fatalf("native headers = %#v", native.Headers)
	}
}

func TestLiteralHTTPHeadersNeedNoEnvironmentDisclosure(t *testing.T) {
	setup := spec.Setup{MCP: map[string]spec.MCPServer{"tracker": {
		Name:      "tracker",
		Transport: "http",
		URL:       "https://mcp.example.com/mcp",
		Headers:   map[string]string{"X-Workspace": "acme"},
	}}}

	for _, implementation := range []adapter.Adapter{copilot.Adapter{}, claudecode.Adapter{}} {
		compiled, err := implementation.Compile(setup)
		if err != nil || compiled.MCP["tracker"].Disclosures != nil || !bytes.Contains(compiled.Entries[0].Content, []byte(`"headers":{"X-Workspace":"acme"}`)) {
			t.Fatalf("%s: %#v %v", implementation.Definition().Client, compiled, err)
		}
	}
}
