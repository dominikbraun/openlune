package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"

	tea "charm.land/bubbletea/v2"
)

func TestClientPickerMovesChoosesAndCancels(t *testing.T) {
	var output bytes.Buffer
	choices := []client.ID{client.Copilot, client.ClaudeCode, client.GrokBuild}
	var model tea.Model = clientPicker{
		view:    newPresenter(&output, Terminal{}, "never", true),
		choices: choices,
	}
	press := func(key tea.KeyPressMsg) tea.Cmd {
		t.Helper()
		updated, command := model.Update(key)
		model = updated

		return command
	}

	list := model.View().Content

	for _, want := range []string{"› GitHub Copilot", "Claude Code     claude-code", "Grok Build      grok-build", "enter select"} {
		if !strings.Contains(list, want) {
			t.Fatalf("list omitted %q: %s", want, list)
		}
	}

	// Moving up from the first choice wraps to the last; down wraps back.
	for _, step := range []struct {
		key  rune
		want client.ID
	}{
		{
			key:  tea.KeyUp,
			want: client.GrokBuild,
		},
		{
			key:  tea.KeyDown,
			want: client.Copilot,
		},
		{
			key:  tea.KeyDown,
			want: client.ClaudeCode,
		},
	} {
		if press(tea.KeyPressMsg{Code: step.key}) != nil || choices[model.(clientPicker).cursor] != step.want {
			t.Fatalf("cursor on %s, want %s", choices[model.(clientPicker).cursor], step.want)
		}
	}

	if !strings.Contains(model.View().Content, "› Claude Code") {
		t.Fatalf("list does not mark the current choice: %s", model.View().Content)
	}

	cancelled, quit := model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if quit == nil || cancelled.(clientPicker).chosen {
		t.Fatal("escape chose a client")
	}

	if press(tea.KeyPressMsg{Code: tea.KeyEnter}) == nil || !model.(clientPicker).chosen || model.View().Content != "" {
		t.Fatalf("enter did not choose and clear the list: %q", model.View().Content)
	}
}
