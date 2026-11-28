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

// repository returns a directory containing the explicitly chosen manifest,
// which must exist to be remembered.
func repository(t *testing.T, manifestPath string) string {
	t.Helper()

	root := t.TempDir()
	if manifestPath == "" {
		return root
	}

	name := filepath.Join(root, filepath.FromSlash(manifestPath))
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(name, nil, 0600); err != nil {
		t.Fatal(err)
	}

	return root
}

func TestSelectionPrecedenceAndPersistence(t *testing.T) {
	for _, test := range []struct {
		name             string
		saved            state.Selection
		explicitClient   client.ID
		explicitManifest string
		readOnly         bool
		want             state.Selection
		wantSave         bool
	}{
		{
			name:           "fresh explicit client",
			explicitClient: client.Copilot,
			want: state.Selection{
				Client:       client.Copilot,
				ManifestPath: manifest.DefaultPath,
			},
			wantSave: true,
		},
		{
			name: "reuse both saved choices",
			saved: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: "config/team.yaml",
			},
			want: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: "config/team.yaml",
			},
		},
		{
			name: "client override preserves manifest",
			saved: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: "config/team.yaml",
			},
			explicitClient: client.Copilot,
			want: state.Selection{
				Client:       client.Copilot,
				ManifestPath: "config/team.yaml",
			},
			wantSave: true,
		},
		{
			name: "manifest override preserves client and normalizes path",
			saved: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: "old.yaml",
			},
			explicitManifest: "./team's config//manifest.yaml",
			want: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: "team's config/manifest.yaml",
			},
			wantSave: true,
		},
		{
			name: "explicit default resets custom path",
			saved: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: "old.yaml",
			},
			explicitManifest: manifest.DefaultPath,
			want: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: manifest.DefaultPath,
			},
			wantSave: true,
		},
		{
			name: "verify overrides do not persist",
			saved: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: "old.yaml",
			},
			explicitClient:   client.Copilot,
			explicitManifest: "other.yaml",
			readOnly:         true,
			want: state.Selection{
				Client:       client.Copilot,
				ManifestPath: "other.yaml",
			},
		},
		{
			name: "verify reuses custom path",
			saved: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: "config/team.yaml",
			},
			readOnly: true,
			want: state.Selection{
				Client:       client.ClaudeCode,
				ManifestPath: "config/team.yaml",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &recordingStore{saved: test.saved}
			resolver := selection.Resolver{Store: store}
			chosen, err := resolver.Resolve(context.Background(), selection.Request{
				RepositoryRoot:   repository(t, test.explicitManifest),
				ExplicitClient:   test.explicitClient,
				ExplicitManifest: test.explicitManifest,
				ReadOnly:         test.readOnly,
			})
			if err != nil || chosen != test.want {
				t.Fatalf("selection: %#v, %v; want %#v", chosen, err, test.want)
			}

			if test.wantSave {
				if !reflect.DeepEqual(store.saves, []state.Selection{test.want}) {
					t.Fatalf("saved choices: %#v", store.saves)
				}
			} else if len(store.saves) != 0 {
				t.Fatal("read-only or reused selection was saved", store.saves)
			}
		})
	}
}

func TestExplicitSelectionRepairsMalformedState(t *testing.T) {
	for _, explicitManifest := range []string{"", "custom.yaml"} {
		store := &recordingStore{loadError: errors.New("corrupt state")}
		resolver := selection.Resolver{Store: store}
		chosen, err := resolver.Resolve(context.Background(), selection.Request{
			RepositoryRoot:   repository(t, explicitManifest),
			ExplicitClient:   client.ClaudeCode,
			ExplicitManifest: explicitManifest,
		})
		wantManifest := explicitManifest
		if wantManifest == "" {
			wantManifest = manifest.DefaultPath
		}

		if err != nil || chosen.Client != client.ClaudeCode || chosen.ManifestPath != wantManifest || !reflect.DeepEqual(store.saves, []state.Selection{chosen}) {
			t.Fatalf("explicit repair: %#v, %v, %#v", chosen, err, store)
		}
	}
}

func TestInteractiveSelectionRemembersManifest(t *testing.T) {
	store := &recordingStore{}
	resolver := selection.Resolver{
		Store: store,
		Prompt: func(ctx context.Context, choices []client.ID) (client.ID, error) {
			if !reflect.DeepEqual(choices, []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.Antigravity, client.Cursor}) {
				t.Fatalf("choices = %v", choices)
			}

			return client.ClaudeCode, nil
		},
	}
	chosen, err := resolver.Resolve(context.Background(), selection.Request{
		RepositoryRoot:   repository(t, "custom.yaml"),
		ExplicitManifest: "custom.yaml",
	})
	if err != nil || chosen.Client != client.ClaudeCode || chosen.ManifestPath != "custom.yaml" || !reflect.DeepEqual(store.saves, []state.Selection{chosen}) {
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
			name:     "manifest alone cannot repair unknown client",
			store:    &recordingStore{loadError: failure},
			manifest: "custom.yaml",
			cause:    failure,
		},
		{
			name:  "unknown saved client",
			store: &recordingStore{saved: state.Selection{Client: "unknown"}},
		},
		{
			name: "missing explicit manifest keeps the saved one",
			store: &recordingStore{saved: state.Selection{
				Client:       client.Copilot,
				ManifestPath: manifest.DefaultPath,
			}},
			manifest: "mistyped.yaml",
		},
		{
			name:     "explicit manifest is a directory",
			store:    &recordingStore{},
			explicit: client.Copilot,
			manifest: "directory",
		},
		{
			name:     "explicit manifest below a file",
			store:    &recordingStore{},
			explicit: client.Copilot,
			manifest: "file/manifest.yaml",
		},
		{
			name:     "unsafe explicit manifest",
			store:    &recordingStore{},
			explicit: client.Copilot,
			manifest: "../escape.yaml",
		},
		{
			name: "unsafe saved manifest",
			store: &recordingStore{saved: state.Selection{
				Client:       client.Copilot,
				ManifestPath: "../escape.yaml",
			}},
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
			root := repository(t, "file")
			if err := os.Mkdir(filepath.Join(root, "directory"), 0700); err != nil {
				t.Fatal(err)
			}

			chosen, err := resolver.Resolve(context.Background(), selection.Request{
				RepositoryRoot:   root,
				ExplicitClient:   test.explicit,
				ExplicitManifest: test.manifest,
				ReadOnly:         test.readOnly,
			})
			if err == nil || chosen != (state.Selection{}) || len(test.store.saves) != 0 || (test.cause != nil && !errors.Is(err, test.cause)) {
				t.Fatalf("failure handling: %#v, %v, %#v", chosen, err, test.store)
			}
		})
	}

	store := &recordingStore{saveError: failure}
	chosen, err := (selection.Resolver{Store: store}).Resolve(context.Background(), selection.Request{
		RepositoryRoot: t.TempDir(),
		ExplicitClient: client.Copilot,
	})
	if !errors.Is(err, failure) || chosen != (state.Selection{}) {
		t.Fatalf("persistence failure was hidden: %#v, %v", chosen, err)
	}
}

func TestResolverWithRealStore(t *testing.T) {
	root := repository(t, "custom/manifest.yaml")
	resolver := selection.Resolver{Store: state.FileSelectionStore{}}
	request := selection.Request{
		RepositoryRoot:   root,
		ExplicitClient:   client.Copilot,
		ExplicitManifest: "custom/manifest.yaml",
	}
	if _, err := resolver.Resolve(context.Background(), request); err != nil {
		t.Fatal(err)
	}

	request.ExplicitClient = ""
	request.ExplicitManifest = ""
	chosen, err := resolver.Resolve(context.Background(), request)
	if err != nil || chosen.Client != client.Copilot || chosen.ManifestPath != "custom/manifest.yaml" {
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
	saved     state.Selection
	saves     []state.Selection
	loadError error
	saveError error
}

func (s *recordingStore) LoadSelection(context.Context, string) (state.Selection, error) {
	return s.saved, s.loadError
}

func (s *recordingStore) SaveSelection(_ context.Context, _ string, chosen state.Selection) error {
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
		want := state.Selection{ManifestPath: manifest.DefaultPath}

		if err != nil || chosen != want || len(store.saves) != 0 {
			t.Fatalf("read-only %t: %#v, %v, %#v", readOnly, chosen, err, store.saves)
		}
	}

	// A saved or explicit client is still the personal choice.
	store := &recordingStore{saved: state.Selection{
		Client:       client.Cursor,
		ManifestPath: manifest.DefaultPath,
	}}
	chosen, err := (selection.Resolver{
		Store:     store,
		Manifests: manifest.FileLoader{},
	}).Resolve(context.Background(), selection.Request{RepositoryRoot: root})
	if err != nil || chosen.Client != client.Cursor {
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
