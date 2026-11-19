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
	granted, deviations, err := adapter.MapTools(requested, catalog)
	if err != nil || deviations != nil || !reflect.DeepEqual(granted, want) {
		t.Fatalf("lookup, deduplication, or native ordering failed: %#v %v %v", granted, deviations, err)
	}

	granted[0].Capabilities[0] = "changed"
	repeated, _, err := adapter.MapTools(requested, catalog)
	if err != nil || !reflect.DeepEqual(repeated, want) {
		t.Fatal("returned tool metadata aliases the catalog", err)
	}

	granted, _, err = adapter.MapTools([]spec.Capability{"files.read", "shell.execute"}, catalog)
	if err == nil || !strings.Contains(err.Error(), "unsupported capability \"shell.execute\"") || granted != nil {
		t.Fatalf("invalid request returned grants or lacked context: %#v %v", granted, err)
	}
}

func TestMapToolsNamesGrantsBeyondTheRequest(t *testing.T) {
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
		requested  []spec.Capability
		want       []adapter.Tool
		deviations []string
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
		{
			requested:  []spec.Capability{"web.search"},
			want:       []adapter.Tool{web},
			deviations: []string{`No native tool grants web.search alone; "web" also grants web.fetch.`},
		},
		{
			requested: []spec.Capability{"files.read", "web.search"},
			want:      []adapter.Tool{browse},
		},
	} {
		got, deviations, err := adapter.MapTools(test.requested, catalog)
		if err != nil || !reflect.DeepEqual(got, test.want) || !reflect.DeepEqual(deviations, test.deviations) {
			t.Fatalf("request %v: tools = %#v, deviations = %#v, error = %v", test.requested, got, deviations, err)
		}
	}
}
