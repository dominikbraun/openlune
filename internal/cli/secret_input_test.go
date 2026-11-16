package cli

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

func TestSecretInputNeverRendersValue(t *testing.T) {
	field := textinput.New()
	field.EchoMode = textinput.EchoNone
	field.Focus()
	model := secretInput{field: field}
	prompt := model.View().Content
	if !strings.Contains(prompt, "Paste secret value") || !strings.Contains(prompt, "input hidden") || !strings.Contains(prompt, "Enter") {
		t.Fatal("hidden input does not explain where or how to enter a value")
	}

	updated, _ := model.Update(tea.PasteMsg{Content: "credential-sentinel 日本語"})
	model = updated.(secretInput)
	if model.field.Value() != "credential-sentinel 日本語" || model.View().Content != prompt {
		t.Fatal("hidden input changed or rendered the value")
	}

	updated, command := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !updated.(secretInput).accepted || command == nil {
		t.Fatal("Enter did not accept the credential")
	}

	for _, character := range []rune{'c', 'd'} {
		updated, command = model.Update(tea.KeyPressMsg{
			Code: character,
			Mod:  tea.ModCtrl,
		})
		if updated.(secretInput).accepted || command == nil {
			t.Fatal("cancellation accepted the credential")
		}
	}
}
