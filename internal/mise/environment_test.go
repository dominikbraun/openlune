package mise

import (
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/processenv"
)

func TestLaunchEnvironmentPreservesProcessVariableNames(t *testing.T) {
	discovered := map[string]string{
		"PATH":         "/usr/bin:/bin",
		"service.name": "from mise",
		"1option":      "numeric prefix",
	}
	overrides := map[string]string{
		"service.name": "caller override",
		"feature-flag": "enabled",
		"选项":           "literal value",
	}
	environment, err := LaunchEnvironment(t.TempDir(), "/managed/home", discovered, overrides)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range []string{"service.name=caller override", "1option=numeric prefix", "feature-flag=enabled", "选项=literal value"} {
		key, value, _ := strings.Cut(entry, "=")
		entry = processenv.Key(key) + "=" + value
		if !slices.Contains(environment, entry) {
			t.Fatalf("lost literal environment entry %q: %v", entry, environment)
		}
	}
}

func TestLaunchEnvironmentRejectsMalformedEntries(t *testing.T) {
	for _, values := range []map[string]string{
		{"": "value"},
		{"a=b": "value"},
		{"a\x00b": "value"},
		{"\xff": "value"},
		{"valid": "bad\x00value"},
		{"valid": "\xff"},
	} {
		if _, err := LaunchEnvironment(t.TempDir(), "/managed/home", map[string]string{"PATH": "/usr/bin"}, values); err == nil {
			t.Fatalf("accepted malformed caller environment: %q", values)
		}

		values["PATH"] = "/usr/bin"
		if _, err := LaunchEnvironment(t.TempDir(), "/managed/home", values, nil); err == nil {
			t.Fatalf("accepted malformed discovered environment: %q", values)
		}
	}

	for _, name := range []string{"HOME", "PATH", "MISE_DATA_DIR"} {
		if err := ValidateEnvironment(map[string]string{name: "override"}); err == nil {
			t.Fatalf("accepted reserved managed variable %s", name)
		}
	}
}
