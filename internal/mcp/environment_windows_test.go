package mcp

import (
	"testing"

	"github.com/dominikbraun/openlune/internal/spec"
)

func TestEnvironmentSourcesFollowWindowsAliases(t *testing.T) {
	sources := map[string]spec.EnvironmentSources{
		"Token": {"env:SECRET", "secret:backup"},
		"TOKEN": {"env:secret", "secret:backup"},
	}

	if err := validateEnvironmentFrom(nil, sources, false); err != nil {
		t.Fatal(err)
	}

	if err := validateEnvironmentFrom(map[string]string{"token": "literal"}, sources, false); err == nil {
		t.Fatal("accepted literal and referenced aliases")
	}

	sources["Token"] = spec.EnvironmentSources{"secret:backup", "env:secret"}
	if err := validateEnvironmentFrom(nil, sources, false); err == nil {
		t.Fatal("accepted conflicting ordered reference aliases")
	}

	sources["Token"] = spec.EnvironmentSources{"env:secret", "secret:BACKUP"}
	if err := validateEnvironmentFrom(nil, sources, false); err == nil {
		t.Fatal("folded literal secret names")
	}

	sources["Token"] = spec.EnvironmentSources{"env:OTHER"}
	if err := validateEnvironmentFrom(nil, sources, false); err == nil {
		t.Fatal("accepted conflicting reference aliases")
	}

	for _, target := range []string{"Path", "mise_data_dir", "UserProfile", "SystemRoot", "AppData"} {
		if err := validateEnvironmentFrom(nil, map[string]spec.EnvironmentSources{target: {"env:SOURCE"}}, true); err == nil {
			t.Fatalf("accepted reserved managed alias %s", target)
		}
	}
}
