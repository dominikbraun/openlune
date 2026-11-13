package adapter_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestMapToolsUsesCapabilityLookupAndFullFootprints(t *testing.T) {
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
	catalog := map[spec.Capability][]adapter.Tool{
		"files.read":   {view, preview},
		"files.find":   {scan},
		"files.search": {scan},
	}
	order := []string{"scan", "view", "preview"}
	requested := []spec.Capability{"files.search", "files.read", "files.find", "files.read"}
	want := []adapter.Tool{scan, view, preview}
	granted, err := adapter.MapTools(requested, catalog, order)
	if err != nil || !reflect.DeepEqual(granted, want) {
		t.Fatalf("lookup, deduplication, or native ordering failed: %#v %v", granted, err)
	}

	granted[0].Capabilities[0] = "changed"
	repeated, err := adapter.MapTools(requested, catalog, order)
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
		granted, err := adapter.MapTools(test.requested, catalog, order)

		if err == nil || !strings.Contains(err.Error(), test.message) || granted != nil {
			t.Fatalf("invalid request returned grants or lacked context: %#v %v", granted, err)
		}
	}
}

func TestMapToolsRejectsIncompleteOrInconsistentCatalogs(t *testing.T) {
	for _, test := range []struct {
		name      string
		requested []spec.Capability
		catalog   map[spec.Capability][]adapter.Tool
		order     []string
		message   string
	}{
		{
			name:      "empty mapping",
			requested: []spec.Capability{"files.read"},
			catalog:   map[spec.Capability][]adapter.Tool{"files.read": nil},
			message:   "unsupported capability",
		},
		{
			name:      "missing output order",
			requested: []spec.Capability{"files.read"},
			catalog: map[spec.Capability][]adapter.Tool{"files.read": {
				{
					Name:         "view",
					Capabilities: []spec.Capability{"files.read"},
				},
			}},
			message: "view",
		},
		{
			name:      "inconsistent footprints",
			requested: []spec.Capability{"files.find", "files.search"},
			catalog: map[spec.Capability][]adapter.Tool{
				"files.find": {
					{
						Name:         "scan",
						Capabilities: []spec.Capability{"files.find"},
					},
				},
				"files.search": {
					{
						Name:         "scan",
						Capabilities: []spec.Capability{"files.search"},
					},
				},
			},
			order:   []string{"scan"},
			message: "inconsistent capability footprints",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			granted, err := adapter.MapTools(test.requested, test.catalog, test.order)

			if err == nil || !strings.Contains(err.Error(), test.message) || granted != nil {
				t.Fatalf("invalid catalog returned grants or lacked context: %#v %v", granted, err)
			}
		})
	}
}
