package mcp

import "testing"

func TestEnvironmentSourcesFollowWindowsAliases(t *testing.T) {
	sources := map[string]string{
		"Token": "env:SECRET",
		"TOKEN": "env:secret",
	}

	if err := validateEnvironmentFrom(nil, sources, false); err != nil {
		t.Fatal(err)
	}

	if err := validateEnvironmentFrom(map[string]string{"token": "literal"}, sources, false); err == nil {
		t.Fatal("accepted literal and referenced aliases")
	}

	sources["Token"] = "env:OTHER"
	if err := validateEnvironmentFrom(nil, sources, false); err == nil {
		t.Fatal("accepted conflicting reference aliases")
	}

	for _, target := range []string{"Path", "mise_data_dir", "UserProfile", "SystemRoot", "AppData"} {
		if err := validateEnvironmentFrom(nil, map[string]string{target: "env:SOURCE"}, true); err == nil {
			t.Fatalf("accepted reserved managed alias %s", target)
		}
	}
}
