package selection_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/selection"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestExplicitSelectionBypassesSavedState(t *testing.T) {
	store := &recordingStore{loadError: errors.New("corrupt state")}
	resolver := selection.Resolver{
		Store: store,
		Prompt: func(context.Context, []client.ID) (client.ID, error) {
			t.Fatal("prompted despite explicit choice")

			return "", nil
		},
	}
	id, err := resolver.Resolve(context.Background(), selection.Request{
		RepositoryRoot: t.TempDir(),
		ExplicitClient: client.ClaudeCode,
	})

	if err != nil || id != client.ClaudeCode || store.loads != 0 || !reflect.DeepEqual(store.saves, []client.ID{client.ClaudeCode}) {
		t.Fatalf("explicit precedence: %q, %v, %#v", id, err, store)
	}
}

func TestSavedChoiceAndInteractiveSelection(t *testing.T) {
	for _, saved := range []client.ID{"", client.CopilotCLI} {
		t.Run(string(saved), func(t *testing.T) {
			store := &recordingStore{saved: saved}
			prompted := false
			resolver := selection.Resolver{
				Store: store,
				Prompt: func(ctx context.Context, choices []client.ID) (client.ID, error) {
					prompted = true

					if !reflect.DeepEqual(choices, []client.ID{client.CopilotCLI, client.ClaudeCode}) {
						t.Fatalf("choices = %v", choices)
					}

					return client.ClaudeCode, nil
				},
			}
			id, err := resolver.Resolve(context.Background(), selection.Request{RepositoryRoot: t.TempDir()})

			if err != nil {
				t.Fatal(err)
			}

			if saved != "" {
				if id != saved || prompted || len(store.saves) != 0 {
					t.Fatal("saved choice was not reused without prompting/writing")
				}
			} else if id != client.ClaudeCode || !prompted || !reflect.DeepEqual(store.saves, []client.ID{client.ClaudeCode}) {
				t.Fatal("interactive choice was not persisted")
			}
		})
	}
}

func TestResolutionFailuresDoNotRememberChoice(t *testing.T) {
	failure := errors.New("injected failure")
	cases := []struct {
		name     string
		store    *recordingStore
		prompt   selection.Prompt
		explicit client.ID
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
			name:  "corrupt saved state",
			store: &recordingStore{loadError: failure},
			cause: failure,
		},
		{
			name:  "unknown saved client",
			store: &recordingStore{saved: "unknown"},
		},
		{
			name:  "prompt cancellation",
			store: &recordingStore{},
			prompt: func(context.Context, []client.ID) (client.ID, error) {
				return "", context.Canceled
			},
			cause: context.Canceled,
		},
		{
			name:  "invalid prompt response",
			store: &recordingStore{},
			prompt: func(context.Context, []client.ID) (client.ID, error) {
				return "unknown", nil
			},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			resolver := selection.Resolver{
				Store:  test.store,
				Prompt: test.prompt,
			}
			id, err := resolver.Resolve(context.Background(), selection.Request{
				RepositoryRoot: t.TempDir(),
				ExplicitClient: test.explicit,
			})

			if err == nil || id != "" || len(test.store.saves) != 0 || (test.cause != nil && !errors.Is(err, test.cause)) {
				t.Fatalf("failure handling: %q, %v, %#v", id, err, test.store)
			}
		})
	}

	store := &recordingStore{saveError: failure}
	resolver := selection.Resolver{Store: store}
	id, err := resolver.Resolve(context.Background(), selection.Request{
		RepositoryRoot: t.TempDir(),
		ExplicitClient: client.CopilotCLI,
	})

	if !errors.Is(err, failure) || id != "" {
		t.Fatalf("persistence failure was hidden: %q, %v", id, err)
	}
}

func TestResolverWithRealStore(t *testing.T) {
	root := t.TempDir()
	resolver := selection.Resolver{Store: state.FileSelectionStore{}}
	request := selection.Request{
		RepositoryRoot: root,
		ExplicitClient: client.CopilotCLI,
	}

	if _, err := resolver.Resolve(context.Background(), request); err != nil {
		t.Fatal(err)
	}

	request.ExplicitClient = ""

	if id, err := resolver.Resolve(context.Background(), request); err != nil || id != client.CopilotCLI {
		t.Fatalf("saved selection round trip: %q, %v", id, err)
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
	loads     int
	saves     []client.ID
	loadError error
	saveError error
}

func (s *recordingStore) LoadClient(context.Context, string) (client.ID, error) {
	s.loads++

	return s.saved, s.loadError
}

func (s *recordingStore) SaveClient(_ context.Context, _ string, id client.ID) error {
	s.saves = append(s.saves, id)

	return s.saveError
}
