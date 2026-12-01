package selection_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/selection"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestSelectionPrecedenceAndPersistence(t *testing.T) {
	for _, test := range []struct {
		name           string
		saved          client.ID
		explicitClient client.ID
		manifestPath   string
		readOnly       bool
		want           selection.Choice
		wantSave       bool
	}{
		{
			name:           "fresh explicit client",
			explicitClient: client.Copilot,
			want: selection.Choice{
				Client:       client.Copilot,
				ManifestPath: manifest.DefaultPath,
			},
			wantSave: true,
		},
		{
			name:  "reuse saved client with the default manifest",
			saved: client.ClaudeCode,
			want: selection.Choice{
				Client:       client.ClaudeCode,
				ManifestPath: manifest.DefaultPath,
			},
		},
		{
			name:           "client override",
			saved:          client.ClaudeCode,
			explicitClient: client.Copilot,
			want: selection.Choice{
				Client:       client.Copilot,
				ManifestPath: manifest.DefaultPath,
			},
			wantSave: true,
		},
		{
			name:         "manifest applies to the command and is normalized, not saved",
			saved:        client.ClaudeCode,
			manifestPath: "./team's config//manifest.yaml",
			want: selection.Choice{
				Client:       client.ClaudeCode,
				ManifestPath: "team's config/manifest.yaml",
			},
		},
		{
			name:           "verify overrides do not persist",
			saved:          client.ClaudeCode,
			explicitClient: client.Copilot,
			manifestPath:   "other.yaml",
			readOnly:       true,
			want: selection.Choice{
				Client:       client.Copilot,
				ManifestPath: "other.yaml",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &recordingStore{saved: test.saved}
			resolver := selection.Resolver{Store: store}
			chosen, err := resolver.Resolve(context.Background(), selection.Request{
				RepositoryRoot: t.TempDir(),
				ExplicitClient: test.explicitClient,
				ManifestPath:   test.manifestPath,
				ReadOnly:       test.readOnly,
			})
			if err != nil || chosen != test.want {
				t.Fatalf("selection: %#v, %v; want %#v", chosen, err, test.want)
			}

			if test.wantSave {
				if !reflect.DeepEqual(store.saves, []client.ID{test.want.Client}) {
					t.Fatalf("saved choices: %#v", store.saves)
				}
			} else if len(store.saves) != 0 {
				t.Fatal("read-only or reused selection was saved", store.saves)
			}
		})
	}
}

func TestExplicitSelectionRepairsMalformedState(t *testing.T) {
	store := &recordingStore{loadError: errors.New("corrupt state")}
	resolver := selection.Resolver{Store: store}
	chosen, err := resolver.Resolve(context.Background(), selection.Request{
		RepositoryRoot: t.TempDir(),
		ExplicitClient: client.ClaudeCode,
	})
	if err != nil || chosen.Client != client.ClaudeCode || !reflect.DeepEqual(store.saves, []client.ID{client.ClaudeCode}) {
		t.Fatalf("explicit repair: %#v, %v, %#v", chosen, err, store)
	}
}

func TestInteractiveSelectionRemembersOnlyClient(t *testing.T) {
	store := &recordingStore{}
	resolver := selection.Resolver{
		Store: store,
		Prompt: func(ctx context.Context, choices []client.ID) (client.ID, error) {
			if !reflect.DeepEqual(choices, []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.Antigravity, client.GrokBuild}) {
				t.Fatalf("choices = %v", choices)
			}

			return client.ClaudeCode, nil
		},
	}
	chosen, err := resolver.Resolve(context.Background(), selection.Request{
		RepositoryRoot: t.TempDir(),
		ManifestPath:   "custom.yaml",
	})
	if err != nil || chosen.Client != client.ClaudeCode || chosen.ManifestPath != "custom.yaml" || !reflect.DeepEqual(store.saves, []client.ID{client.ClaudeCode}) {
		t.Fatalf("interactive selection: %#v, %v, %#v", chosen, err, store)
	}
}

func TestResolutionFailuresDoNotRememberChoice(t *testing.T) {
	failure := errors.New("injected failure")
	cases := []struct {
		name     string
		store    *recordingStore
		prompt   selection.Prompt
		explicit client.ID
		manifest string
		readOnly bool
		cause    error
	}{
		{
			name:  "noninteractive",
			store: &recordingStore{},
		},
		{
			name:     "invalid explicit",
			store:    &recordingStore{},
			explicit: "unknown",
		},
		{
			name:     "unknown old client identifier",
			store:    &recordingStore{},
			explicit: "copilot-cli",
		},
		{
			name:     "unknown Gemini client identifier",
			store:    &recordingStore{},
			explicit: "gemini-cli",
		},
		{
			name:  "corrupt saved state",
			store: &recordingStore{loadError: failure},
			cause: failure,
		},
		{
			name:     "manifest cannot repair unknown client",
			store:    &recordingStore{loadError: failure},
			manifest: "custom.yaml",
			cause:    failure,
		},
		{
			name:  "unknown saved client",
			store: &recordingStore{saved: "unknown"},
		},
		{
			name:     "unsafe explicit manifest",
			store:    &recordingStore{},
			explicit: client.Copilot,
			manifest: "../escape.yaml",
		},
		{
			name:   "prompt cancellation",
			store:  &recordingStore{},
			prompt: func(context.Context, []client.ID) (client.ID, error) { return "", context.Canceled },
			cause:  context.Canceled,
		},
		{
			name:   "invalid prompt response",
			store:  &recordingStore{},
			prompt: func(context.Context, []client.ID) (client.ID, error) { return "unknown", nil },
		},
		{
			name:     "verify never prompts",
			store:    &recordingStore{},
			readOnly: true,
			prompt: func(context.Context, []client.ID) (client.ID, error) {
				t.Fatal("read-only resolution prompted")

				return client.Copilot, nil
			},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			resolver := selection.Resolver{
				Store:  test.store,
				Prompt: test.prompt,
			}
			chosen, err := resolver.Resolve(context.Background(), selection.Request{
				RepositoryRoot: t.TempDir(),
				ExplicitClient: test.explicit,
				ManifestPath:   test.manifest,
				ReadOnly:       test.readOnly,
			})
			if err == nil || chosen != (selection.Choice{}) || len(test.store.saves) != 0 || (test.cause != nil && !errors.Is(err, test.cause)) {
				t.Fatalf("failure handling: %#v, %v, %#v", chosen, err, test.store)
			}
		})
	}

	store := &recordingStore{saveError: failure}
	chosen, err := (selection.Resolver{Store: store}).Resolve(context.Background(), selection.Request{
		RepositoryRoot: t.TempDir(),
		ExplicitClient: client.Copilot,
	})
	if !errors.Is(err, failure) || chosen != (selection.Choice{}) {
		t.Fatalf("persistence failure was hidden: %#v, %v", chosen, err)
	}
}

func TestResolverWithRealStore(t *testing.T) {
	root := t.TempDir()
	resolver := selection.Resolver{Store: state.FileSelectionStore{}}
	request := selection.Request{
		RepositoryRoot: root,
		ExplicitClient: client.Copilot,
		ManifestPath:   "custom/manifest.yaml",
	}
	if _, err := resolver.Resolve(context.Background(), request); err != nil {
		t.Fatal(err)
	}

	// A plain follow-up keeps the client but not the per-command manifest.
	request.ExplicitClient = ""
	request.ManifestPath = ""
	chosen, err := resolver.Resolve(context.Background(), request)
	want := selection.Choice{
		Client:       client.Copilot,
		ManifestPath: manifest.DefaultPath,
	}
	if err != nil || chosen != want {
		t.Fatalf("saved selection round trip: %#v, %v", chosen, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := resolver.Resolve(ctx, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}

	if _, err := (selection.Resolver{}).Resolve(context.Background(), request); err == nil {
		t.Fatal("accepted missing dependencies")
	}
}

type recordingStore struct {
	saved     client.ID
	saves     []client.ID
	loadError error
	saveError error
}

func (s *recordingStore) LoadSelection(context.Context, string) (client.ID, error) {
	return s.saved, s.loadError
}

func (s *recordingStore) SaveSelection(_ context.Context, _ string, chosen client.ID) error {
	s.saves = append(s.saves, chosen)

	return s.saveError
}

func TestCommittedClientsNeedNoChoice(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, filepath.FromSlash(manifest.DefaultPath))
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(name, []byte("version: \"0.1\"\ncommit: [claude-code]\n"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, readOnly := range []bool{false, true} {
		store := &recordingStore{}
		resolver := selection.Resolver{
			Store:     store,
			Manifests: manifest.FileLoader{},
			Prompt: func(context.Context, []client.ID) (client.ID, error) {
				t.Fatal("committing manifest prompted for a client")

				return "", nil
			},
		}
		chosen, err := resolver.Resolve(context.Background(), selection.Request{
			RepositoryRoot: root,
			ReadOnly:       readOnly,
		})
		want := selection.Choice{ManifestPath: manifest.DefaultPath}

		if err != nil || chosen != want || len(store.saves) != 0 {
			t.Fatalf("read-only %t: %#v, %v, %#v", readOnly, chosen, err, store.saves)
		}
	}

	// A saved or explicit client is still the personal choice.
	store := &recordingStore{saved: client.GrokBuild}
	chosen, err := (selection.Resolver{
		Store:     store,
		Manifests: manifest.FileLoader{},
	}).Resolve(context.Background(), selection.Request{RepositoryRoot: root})
	if err != nil || chosen.Client != client.GrokBuild {
		t.Fatalf("saved client beside committed ones: %#v, %v", chosen, err)
	}

	// Without commit, choosing stays required.
	if err := os.WriteFile(name, []byte("version: \"0.1\"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	_, err = (selection.Resolver{
		Store:     &recordingStore{},
		Manifests: manifest.FileLoader{},
	}).Resolve(context.Background(), selection.Request{RepositoryRoot: root})
	if err == nil || !strings.Contains(err.Error(), "no client selected") {
		t.Fatalf("manifest without commit: %v", err)
	}

	// A manifest that does not load is reported before a client is asked
	// for or saved.
	for _, content := range []string{"version: \"0.1\"\ncommit: []\n", "version: \"0.1\"\ncommit: [claude]\n"} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}

		store := &recordingStore{}
		_, err := (selection.Resolver{
			Store:     store,
			Manifests: manifest.FileLoader{},
			Prompt: func(context.Context, []client.ID) (client.ID, error) {
				t.Fatal("prompted for a client of a manifest that does not load")

				return "", nil
			},
		}).Resolve(context.Background(), selection.Request{RepositoryRoot: root})
		if err == nil || !strings.Contains(err.Error(), "commit") || len(store.saves) != 0 {
			t.Fatalf("%q: %v, %#v", content, err, store.saves)
		}
	}
}
