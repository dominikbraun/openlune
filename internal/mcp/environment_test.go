package mcp

import (
	"errors"
	"os"
	"reflect"
	"runtime"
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
			if runtime.GOOS == "windows" && test.name == "invalid environment" {
				t.Skip("Windows environment encoding cannot retain invalid UTF-8")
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

		for _, want := range append([]string{"my-server", "MY_TOKEN"}, sources...) {
			if !strings.Contains(message, want) {
				t.Fatalf("missing %q in %s", want, message)
			}
		}

		for _, reference := range sources {
			if strings.HasPrefix(reference, "env:") && !strings.Contains(message, "inherited launcher process environment") || strings.HasPrefix(reference, "secret:") && !strings.Contains(message, "openlune secret set") {
				t.Fatalf("missing remediation in %s", message)
			}
		}
	}
}
