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
			message:   "unrequested capability \"files.search\"",
		},
		{
			requested: []spec.Capability{"files.read", "files.search"},
			message:   "unrequested capability \"files.find\"",
		},
	} {
		granted, err := adapter.MapTools(test.requested, catalog)

		if err == nil || !strings.Contains(err.Error(), test.message) || granted != nil {
			t.Fatalf("invalid request returned grants or lacked context: %#v %v", granted, err)
		}
	}
}
