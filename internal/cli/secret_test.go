package cli_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/credentialstore"
)

type secretStore struct {
	values map[string]string
	err    error
	calls  int
}

func (store *secretStore) Get(name string) (string, error) {
	store.calls++
	value, exists := store.values[name]
	if !exists {
		return "", credentialstore.ErrNotFound
	}

	return value, store.err
}

func (store *secretStore) Set(name, value string) error {
	store.calls++
	if store.err != nil {
		return store.err
	}

	store.values[name] = value
	return nil
}

func (store *secretStore) Delete(name string) error {
	store.calls++
	if store.err != nil {
		return store.err
	}

	if _, exists := store.values[name]; !exists {
		return credentialstore.ErrNotFound
	}

	delete(store.values, name)
	return nil
}

func TestSecretSetReplacesAndDeleteRemovesWithoutPrintingValues(t *testing.T) {
	store := &secretStore{values: map[string]string{}}
	var output, diagnostics bytes.Buffer
	options := cli.Options{
		Output:      &output,
		ErrorOutput: &diagnostics,
		Interactive: true,
		Secrets:     store,
	}

	for _, value := range []string{"credential-sentinel-${literal}", "", "rotated-credential-sentinel"} {
		input := []byte(value)
		options.ReadSecret = func() ([]byte, error) { return input, nil }
		if code := cli.Run(context.Background(), []string{"secret", "set", "github-token"}, t.TempDir(), nil, options); code != 0 {
			t.Fatalf("set = %d: %s", code, &diagnostics)
		}

		if got, exists := store.values["github-token"]; !exists || got != value {
			t.Fatal("set did not preserve value, including empty")
		}

		for _, character := range input {
			if character != 0 {
				t.Fatal("hidden input buffer was not cleared")
			}
		}
	}

	if code := cli.Run(context.Background(), []string{"secret", "delete", "github-token"}, t.TempDir(), nil, options); code != 0 || len(store.values) != 0 {
		t.Fatalf("delete = %d: %s", code, &diagnostics)
	}

	if code := cli.Run(context.Background(), []string{"secret", "delete", "github-token"}, t.TempDir(), nil, options); code == 0 || !strings.Contains(diagnostics.String(), "missing") {
		t.Fatalf("missing delete = %d: %s", code, &diagnostics)
	}

	if output.Len() != 0 || strings.Contains(diagnostics.String(), "credential-sentinel") {
		t.Fatal("secret value reached output")
	}
}

func TestSecretInputFailuresDoNotStoreOrExposeValues(t *testing.T) {
	for _, test := range []struct {
		name        string
		args        []string
		interactive bool
		input       string
		readError   error
		storeError  error
		cancel      bool
	}{
		{
			name:        "value argument",
			args:        []string{"set", "github-token", "credential-sentinel"},
			interactive: true,
		},
		{
			name:  "pipe",
			args:  []string{"set", "github-token"},
			input: "credential-sentinel",
		},
		{
			name:        "fake terminal",
			args:        []string{"set", "github-token"},
			interactive: true,
		},
		{
			name:        "read failure",
			args:        []string{"set", "github-token"},
			interactive: true,
			input:       "credential-sentinel",
			readError:   errors.New("credential-sentinel"),
		},
		{
			name:        "invalid value",
			args:        []string{"set", "github-token"},
			interactive: true,
			input:       "credential-sentinel\x00",
		},
		{
			name:        "cancel",
			args:        []string{"set", "github-token"},
			interactive: true,
			input:       "credential-sentinel",
			cancel:      true,
		},
		{
			name:        "store failure",
			args:        []string{"set", "github-token"},
			interactive: true,
			input:       "credential-sentinel",
			storeError:  errors.New("credential-sentinel"),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			store := &secretStore{
				values: map[string]string{},
				err:    test.storeError,
			}
			var output, diagnostics bytes.Buffer
			options := cli.Options{
				Input:       strings.NewReader(test.input),
				Output:      &output,
				ErrorOutput: &diagnostics,
				Interactive: test.interactive,
				Secrets:     store,
			}
			if test.input != "" {
				options.ReadSecret = func() ([]byte, error) {
					if test.cancel {
						cancel()
					}
					return []byte(test.input), test.readError
				}
			}

			code := cli.Run(ctx, append([]string{"secret"}, test.args...), t.TempDir(), nil, options)
			if code == 0 || len(store.values) != 0 || strings.Contains(output.String()+diagnostics.String(), "credential-sentinel") || output.Len() != 0 {
				t.Fatalf("failure = %d / %q / %q", code, &output, &diagnostics)
			}

			if test.storeError == nil && store.calls != 0 {
				t.Fatal("input failure reached credential store")
			}

			// A rejected argument list is never echoed; every later failure
			// names the operation and credential.
			if named := strings.Contains(diagnostics.String(), `secret set "github-token": `); named != (len(test.args) == 2) {
				t.Fatalf("failure context: %q", &diagnostics)
			}
		})
	}
}

func TestSecretInputRejectsTerminalTracingBeforeReading(t *testing.T) {
	for _, name := range []string{"TEA_TRACE", "TEA_DEBUG"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "true")
			store := &secretStore{values: map[string]string{}}
			var output, diagnostics bytes.Buffer
			code := cli.Run(context.Background(), []string{"secret", "set", "github-token"}, t.TempDir(), nil, cli.Options{
				Output:      &output,
				ErrorOutput: &diagnostics,
				Interactive: true,
				Secrets:     store,
				ReadSecret: func() ([]byte, error) {
					t.Fatal("read credential with tracing enabled")
					return nil, nil
				},
			})
			if code == 0 || store.calls != 0 || output.Len() != 0 || !strings.Contains(diagnostics.String(), "disable TEA_TRACE") {
				t.Fatalf("tracing rejection = %d / %q / %q", code, &output, &diagnostics)
			}
		})
	}
}
