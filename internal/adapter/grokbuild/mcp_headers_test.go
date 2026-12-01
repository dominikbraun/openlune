package grokbuild_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter/grokbuild"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestHTTPHeadersUseGrokBuildEnvironmentInterpolation(t *testing.T) {
	compiled, err := (grokbuild.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"tracker": {
		Name:      "tracker",
		Transport: "http",
		URL:       "https://mcp.example.com/mcp",
		Headers:   map[string]string{"X-Workspace": "acme"},
		HeadersFrom: map[string]spec.HeaderTemplate{
			"Authorization": {
				{Literal: "Bearer "},
				{Variable: "TRACKER_TOKEN"},
			},
			"X-Route": {
				{Literal: "eu-"},
				{Variable: "TENANT"},
				{Literal: "-v2"},
			},
		},
	}}})
	if err != nil || compiled.Deviations != nil {
		t.Fatalf("compile: %#v %v", compiled.Deviations, err)
	}

	var native struct {
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(compiled.Entries[0].Content, &native); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"X-Workspace":   "acme",
		"Authorization": "Bearer ${env:TRACKER_TOKEN}",
		"X-Route":       "eu-${env:TENANT}-v2",
	}
	if !reflect.DeepEqual(native.Headers, want) {
		t.Fatalf("native headers = %#v", native.Headers)
	}

	disclosures := compiled.MCP["tracker"].Disclosures
	if len(disclosures) != 1 || !strings.Contains(disclosures[0], "TENANT, TRACKER_TOKEN") || !strings.Contains(disclosures[0], "Grok Build") {
		t.Fatalf("disclosures = %#v", disclosures)
	}
}
