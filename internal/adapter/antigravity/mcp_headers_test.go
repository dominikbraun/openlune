package antigravity_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestHTTPHeaderReferencesDeviateToOmittedHeaders(t *testing.T) {
	compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"tracker": {
		Name:      "tracker",
		Transport: "http",
		URL:       "https://mcp.example.com/mcp",
		Headers:   map[string]string{"X-Workspace": "acme"},
		HeadersFrom: map[string]spec.HeaderTemplate{
			"Authorization": {
				{Literal: "Bearer "},
				{Variable: "TRACKER_TOKEN"},
			},
			"X-Api-Key": {{Variable: "TRACKER_KEY"}},
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}

	content := compiled.Entries[0].Content
	var native struct {
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(content, &native); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(native.Headers, map[string]string{"X-Workspace": "acme"}) || bytes.Contains(content, []byte("TRACKER_")) {
		t.Fatalf("native entry must carry only literal headers: %s", content)
	}

	if len(compiled.Deviations) != 2 || compiled.MCP["tracker"].Disclosures != nil {
		t.Fatalf("deviations = %#v, disclosures = %#v", compiled.Deviations, compiled.MCP["tracker"].Disclosures)
	}

	for index, header := range []string{"Authorization", "X-Api-Key"} {
		deviation := compiled.Deviations[index]
		if deviation.Resource.Kind != spec.MCPKind || deviation.Resource.ID != "tracker" || !strings.Contains(deviation.Message, "the "+header+" header") || !strings.Contains(deviation.Message, "omitted") {
			t.Fatalf("deviation %d = %#v", index, deviation)
		}
	}
}

func TestLiteralHTTPHeadersRenderWithoutDeviation(t *testing.T) {
	compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"tracker": {
		Name:      "tracker",
		Transport: "http",
		URL:       "https://mcp.example.com/mcp",
		Headers:   map[string]string{"X-Workspace": "acme"},
	}}})
	if err != nil || compiled.Deviations != nil || !bytes.Contains(compiled.Entries[0].Content, []byte(`"headers":{"X-Workspace":"acme"}`)) {
		t.Fatalf("literal headers: %#v %v", compiled, err)
	}
}
