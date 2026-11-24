package mcp

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/spec"
)

type sourceStore struct {
	values   map[string]string
	failures map[string]error
	reads    []string
}

func (store *sourceStore) Get(name string) (string, error) {
	store.reads = append(store.reads, name)
	if err := store.failures[name]; err != nil {
		return "", err
	}

	if value, exists := store.values[name]; exists {
		return value, nil
	}

	return "", credentialstore.ErrNotFound
}

func (*sourceStore) Set(string, string) error { panic("unexpected write") }
func (*sourceStore) Delete(string) error      { panic("unexpected delete") }

func TestEnvironmentSourcePrecedence(t *testing.T) {
	const present = "OPENLUNE_PRECEDENCE_PRESENT"
	const empty = "OPENLUNE_PRECEDENCE_EMPTY"
	const missing = "OPENLUNE_PRECEDENCE_MISSING"
	t.Setenv(present, "environment")
	t.Setenv(empty, "")
	t.Setenv(missing, "")
	if err := os.Unsetenv(missing); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name    string
		sources spec.EnvironmentSources
		want    string
		reads   []string
	}{
		{
			name:    "environment first",
			sources: spec.EnvironmentSources{"env:" + present, "secret:unavailable"},
			want:    "environment",
		},
		{
			name:    "empty environment wins",
			sources: spec.EnvironmentSources{"env:" + empty, "secret:unavailable"},
			want:    "",
		},
		{
			name:    "secret first",
			sources: spec.EnvironmentSources{"secret:present", "env:" + present, "secret:unavailable"},
			want:    "credential",
			reads:   []string{"present"},
		},
		{
			name:    "empty secret wins",
			sources: spec.EnvironmentSources{"secret:empty", "env:" + present},
			want:    "",
			reads:   []string{"empty"},
		},
		{
			name:    "fall through both kinds",
			sources: spec.EnvironmentSources{"env:" + missing, "secret:missing", "secret:missing-again", "env:" + present, "secret:unavailable"},
			want:    "environment",
			reads:   []string{"missing", "missing-again"},
		},
		{
			name:    "fall through to secret",
			sources: spec.EnvironmentSources{"secret:missing", "env:" + missing, "secret:present", "secret:unavailable"},
			want:    "credential",
			reads:   []string{"missing", "present"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &sourceStore{
				values:   map[string]string{"present": "credential", "empty": ""},
				failures: map[string]error{"unavailable": credentialstore.ErrUnavailable},
			}
			resolved, err := resolveEnvironmentFrom("server", map[string]spec.EnvironmentSources{
				"TOKEN": test.sources,
				"OTHER": {"env:" + empty},
			}, store)
			if err != nil || len(resolved) != 2 || resolved["OTHER"] != "" || resolved["TOKEN"] != test.want || !reflect.DeepEqual(store.reads, test.reads) {
				t.Fatalf("resolved=%v, reads=%v, err=%v", resolved, store.reads, err)
			}
		})
	}
}

func TestEnvironmentSourceFailuresDoNotFallThrough(t *testing.T) {
	const sentinel = "private-value-sentinel"
	t.Setenv("OPENLUNE_INVALID_SOURCE", sentinel+"\xff")

	for _, test := range []struct {
		name    string
		first   string
		values  map[string]string
		failure error
		reads   []string
	}{
		{
			name:    "store unavailable",
			first:   "secret:first",
			failure: credentialstore.ErrUnavailable,
			reads:   []string{"first"},
		},
		{
			name:    "provider error",
			first:   "secret:first",
			failure: errors.New(sentinel),
			reads:   []string{"first"},
		},
		{
			name:   "invalid secret NUL",
			first:  "secret:first",
			values: map[string]string{"first": sentinel + "\x00"},
			reads:  []string{"first"},
		},
		{
			name:   "invalid secret UTF8",
			first:  "secret:first",
			values: map[string]string{"first": sentinel + "\xff"},
			reads:  []string{"first"},
		},
		{
			name:  "invalid environment",
			first: "env:OPENLUNE_INVALID_SOURCE",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.name == "invalid environment" {
				requirePOSIXFixture(t, "Windows environment encoding cannot retain invalid UTF-8")
			}

			store := &sourceStore{
				values:   test.values,
				failures: map[string]error{"first": test.failure},
			}
			resolved, err := resolveEnvironmentFrom("server", map[string]spec.EnvironmentSources{"TOKEN": {test.first, "secret:later"}}, store)
			if err == nil || resolved != nil || !reflect.DeepEqual(store.reads, test.reads) || strings.Contains(err.Error(), sentinel) {
				t.Fatalf("resolved=%v, reads=%v, err=%v", resolved, store.reads, err)
			}
		})
	}
}

func TestAllEnvironmentSourcesMissing(t *testing.T) {
	t.Setenv("OPENLUNE_MISSING_SOURCE", "")
	if err := os.Unsetenv("OPENLUNE_MISSING_SOURCE"); err != nil {
		t.Fatal(err)
	}

	for _, sources := range []spec.EnvironmentSources{
		{"env:OPENLUNE_MISSING_SOURCE"},
		{"secret:team/token"},
		{"secret:one", "env:OPENLUNE_MISSING_SOURCE", "secret:two"},
	} {
		store := &sourceStore{}
		_, err := resolveEnvironmentFrom("my-server", map[string]spec.EnvironmentSources{"MY_TOKEN": sources}, store)
		if err == nil {
			t.Fatal("accepted missing sources")
		}

		message := err.Error()

		for _, want := range []string{"my-server", "MY_TOKEN"} {
			if !strings.Contains(message, want) {
				t.Fatalf("missing %q in %s", want, message)
			}
		}

		for _, reference := range sources {
			kind, source, _ := strings.Cut(reference, ":")

			remedy := fmt.Sprintf("run openlune secret set %q", source)
			if kind == "env" {
				remedy = fmt.Sprintf("set %q in the client's environment", source)
			}

			if !strings.Contains(message, remedy) {
				t.Fatalf("missing remedy %q in %s", remedy, message)
			}
		}
	}
}

func TestCredentialGapsReportPresenceOnly(t *testing.T) {
	const sentinel = "private-value-sentinel"
	const inherited = "OPENLUNE_GAP_INHERITED"
	t.Setenv(inherited, sentinel)

	servers := []ServerPlan{
		{
			ID: "github",
			EnvironmentFrom: map[string]spec.EnvironmentSources{
				"ANY":      {"secret:missing", "secret:present"},
				"ENV_ONLY": {"env:OPENLUNE_GAP_UNSET"},
				"OPTIONAL": {"env:" + inherited, "secret:missing"},
				"PRESENT":  {"secret:present"},
				"REQUIRED": {"secret:missing", "secret:missing-again"},
			},
		},
		{
			ID:  "docs",
			URL: "https://example.test/mcp",
		},
		{
			ID:              "jira",
			EnvironmentFrom: map[string]spec.EnvironmentSources{"TOKEN": {"secret:missing"}},
		},
	}
	store := &sourceStore{values: map[string]string{"present": sentinel}}
	gaps := CredentialGaps(servers, store)

	if len(gaps) != 3 || gaps[0].ServerID != "github" || gaps[0].Target != "OPTIONAL" || gaps[1].Target != "REQUIRED" || gaps[2].ServerID != "jira" {
		t.Fatalf("gaps = %#v", gaps)
	}

	// The launching client's environment decides an env: alternative, even
	// when this process happens to have the variable.
	optional := gaps[0].Message()
	if gaps[0].Missing() || !strings.Contains(optional, `"OPTIONAL"`) || !strings.Contains(optional, inherited) || !strings.Contains(optional, `openlune secret set "missing"`) {
		t.Fatalf("env alternative = %q", optional)
	}

	required := gaps[1].Message()
	if !gaps[1].Missing() || !strings.Contains(required, `openlune secret set "missing" or openlune secret set "missing-again"`) || !gaps[2].Missing() {
		t.Fatalf("missing = %q", required)
	}

	if !reflect.DeepEqual(store.reads, []string{"missing", "present", "missing-again"}) {
		t.Fatalf("lookups = %v", store.reads)
	}

	store = &sourceStore{failures: map[string]error{
		"missing":       errors.New(sentinel),
		"missing-again": errors.New(sentinel),
	}, values: map[string]string{"present": sentinel}}
	gaps = CredentialGaps(servers, store)

	if len(gaps) != 3 {
		t.Fatalf("unavailable gaps = %#v", gaps)
	}

	for _, gap := range gaps {
		message := gap.Message()
		if gap.Missing() || gap.Unchecked != credentialstore.ErrUnavailable || !strings.Contains(message, "could not check") || !strings.Contains(message, credentialstore.ErrUnavailable.Error()) {
			t.Fatalf("unavailable store reported as %q", message)
		}
	}

	for _, gap := range append(gaps, CredentialGaps(servers, &sourceStore{values: map[string]string{"present": sentinel}})...) {
		if strings.Contains(fmt.Sprintf("%#v %s", gap, gap.Message()), sentinel) {
			t.Fatalf("gap exposed a value: %#v", gap)
		}
	}
}
