package adapter_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestMapToolsUsesCatalogOrderAndFullFootprints(t *testing.T) {
	view := adapter.Tool{
		Name:         "view",
		Capabilities: []spec.Capability{"files.read"},
	}
	preview := adapter.Tool{
		Name:         "preview",
		Capabilities: []spec.Capability{"files.read"},
	}
	scan := adapter.Tool{
		Name:         "scan",
		Capabilities: []spec.Capability{"files.find", "files.search"},
	}
	catalog := []adapter.Tool{scan, view, preview}
	requested := []spec.Capability{"files.search", "files.read", "files.find", "files.read"}
	want := []adapter.Tool{scan, view, preview}
	granted, err := adapter.MapTools(requested, catalog)
	if err != nil || !reflect.DeepEqual(granted, want) {
		t.Fatalf("lookup, deduplication, or native ordering failed: %#v %v", granted, err)
	}

	granted[0].Capabilities[0] = "changed"
	repeated, err := adapter.MapTools(requested, catalog)
	if err != nil || !reflect.DeepEqual(repeated, want) {
		t.Fatal("returned tool metadata aliases the catalog", err)
	}

	for _, test := range []struct {
		requested []spec.Capability
		message   string
	}{
		{
			requested: []spec.Capability{"files.read", "shell.execute"},
			message:   "unsupported capability \"shell.execute\"",
		},
		{
			requested: []spec.Capability{"files.find"},
			message:   "native tool \"scan\" requires [files.find files.search]",
		},
		{
			requested: []spec.Capability{"files.read", "files.search"},
			message:   "native tool \"scan\" requires [files.find files.search]",
		},
	} {
		granted, err := adapter.MapTools(test.requested, catalog)

		if err == nil || !strings.Contains(err.Error(), test.message) || granted != nil {
			t.Fatalf("invalid request returned grants or lacked context: %#v %v", granted, err)
		}
	}
}

func TestMapToolsSkipsBroaderToolsWhenNarrowerToolsCoverRequest(t *testing.T) {
	fetch := adapter.Tool{
		Name:         "fetch",
		Capabilities: []spec.Capability{"web.fetch"},
	}
	web := adapter.Tool{
		Name:         "web",
		Capabilities: []spec.Capability{"web.fetch", "web.search"},
	}
	browse := adapter.Tool{
		Name:         "browse",
		Capabilities: []spec.Capability{"web.search", "files.read"},
	}
	catalog := []adapter.Tool{{Name: "unscoped"}, web, fetch, browse}

	for _, test := range []struct {
		requested []spec.Capability
		want      []adapter.Tool
	}{
		{
			requested: []spec.Capability{"web.fetch"},
			want:      []adapter.Tool{fetch},
		},
		{
			requested: []spec.Capability{"web.fetch", "web.search"},
			want:      []adapter.Tool{web, fetch},
		},
		{
			requested: []spec.Capability{},
			want:      []adapter.Tool{},
		},
	} {
		got, err := adapter.MapTools(test.requested, catalog)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Fatalf("request %v: tools = %#v, error = %v", test.requested, got, err)
		}
	}

	got, err := adapter.MapTools([]spec.Capability{"web.search"}, catalog)
	if got != nil || err == nil {
		t.Fatalf("uncovered search returned tools: %#v, %v", got, err)
	}

	for _, alternative := range []string{`native tool "web" requires [web.fetch web.search]`, `native tool "browse" requires [web.search files.read]`} {
		if !strings.Contains(err.Error(), alternative) {
			t.Fatalf("missing alternative %s in %v", alternative, err)
		}
	}
}
