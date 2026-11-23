package codex_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/spec"
)

type codexHeaders struct {
	Static map[string]string `json:"http_headers"`
	Whole  map[string]string `json:"env_http_headers"`
	Bearer string            `json:"bearer_token_env_var"`
}

func compileHeaders(t *testing.T, headers map[string]string, templates map[string]spec.HeaderTemplate) (codexHeaders, adapter.Compilation) {
	t.Helper()

	compiled, err := (codex.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"tracker": {
		Name:        "tracker",
		Transport:   "http",
		URL:         "https://mcp.example.com/mcp",
		Headers:     headers,
		HeadersFrom: templates,
	}}})
	if err != nil {
		t.Fatal(err)
	}

	var native codexHeaders
	if err := json.Unmarshal(compiled.Entries[0].Content, &native); err != nil {
		t.Fatal(err)
	}

	return native, compiled
}

func TestHTTPHeadersUseCodexStaticEnvironmentAndBearerFields(t *testing.T) {
	native, compiled := compileHeaders(t, map[string]string{"X-Workspace": "acme"}, map[string]spec.HeaderTemplate{
		"authorization": {
			{Literal: "Bearer "},
			{Variable: "TRACKER_TOKEN"},
		},
		"X-Api-Key": {{Variable: "TRACKER_KEY"}},
	})
	want := codexHeaders{
		Static: map[string]string{"X-Workspace": "acme"},
		Whole:  map[string]string{"X-Api-Key": "TRACKER_KEY"},
		Bearer: "TRACKER_TOKEN",
	}

	if !reflect.DeepEqual(native, want) || compiled.Deviations != nil {
		t.Fatalf("native headers = %#v, deviations = %#v", native, compiled.Deviations)
	}

	disclosures := compiled.MCP["tracker"].Disclosures
	if len(disclosures) != 1 || !strings.Contains(disclosures[0], "TRACKER_KEY, TRACKER_TOKEN") {
		t.Fatalf("disclosures = %#v", disclosures)
	}
}

func TestInexpressibleHeaderTemplatesDeviateToOmittedHeaders(t *testing.T) {
	for _, test := range []struct {
		name     string
		header   string
		template spec.HeaderTemplate
	}{
		{
			name:   "prefix on another header",
			header: "X-Api-Key",
			template: spec.HeaderTemplate{
				{Literal: "Bearer "},
				{Variable: "TOKEN"},
			},
		},
		{
			name:   "other authorization scheme",
			header: "Authorization",
			template: spec.HeaderTemplate{
				{Literal: "Token "},
				{Variable: "TOKEN"},
			},
		},
		{
			name:   "suffix",
			header: "Authorization",
			template: spec.HeaderTemplate{
				{Literal: "Bearer "},
				{Variable: "TOKEN"},
				{Literal: "!"},
			},
		},
		{
			name:   "two variables",
			header: "X-Route",
			template: spec.HeaderTemplate{
				{Variable: "REGION"},
				{Variable: "TENANT"},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			native, compiled := compileHeaders(t, nil, map[string]spec.HeaderTemplate{
				test.header: test.template,
				"X-Whole":   {{Variable: "KEPT"}},
			})

			if !reflect.DeepEqual(native, codexHeaders{Whole: map[string]string{"X-Whole": "KEPT"}}) {
				t.Fatalf("inexpressible template reached native configuration: %#v", native)
			}

			if len(compiled.Deviations) != 1 || compiled.Deviations[0].Resource.ID != "tracker" || !strings.Contains(compiled.Deviations[0].Message, "the "+test.header+" header is omitted") {
				t.Fatalf("deviations = %#v", compiled.Deviations)
			}

			// Only variables Codex actually reads are worth setting.
			disclosures := compiled.MCP["tracker"].Disclosures
			if len(disclosures) != 1 || !strings.Contains(disclosures[0], "KEPT") || strings.Contains(disclosures[0], "TOKEN") || strings.Contains(disclosures[0], "REGION") {
				t.Fatalf("disclosures = %#v", disclosures)
			}
		})
	}
}
