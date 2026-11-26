package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/dominikbraun/openlune/internal/client"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
)

// chooseClient asks which client this checkout uses. Terminals get a list to
// pick from; other interactive input answers with a client ID.
func chooseClient(ctx context.Context, view *presenter, reader *promptReader, choices []client.ID) (client.ID, error) {
	if input, ok := reader.input.(*os.File); ok && view.terminal.IsTerminal && term.IsTerminal(input.Fd()) {
		program := tea.NewProgram(clientPicker{
			view:    view,
			choices: choices,
		},
			tea.WithInput(input),
			tea.WithOutput(view.output),
			tea.WithContext(ctx),
			tea.WithColorProfile(view.terminal.Profile),
			tea.WithoutSignalHandler(),
			// The wrapped stream cannot report its size; the list needs one line
			// per choice plus its heading, hint and spacing.
			tea.WithWindowSize(view.terminal.Width, len(choices)+6),
		)

		result, err := program.Run()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}

		if err != nil {
			return "", err
		}

		picker := result.(clientPicker)
		if !picker.chosen {
			return "", errors.New("no client chosen")
		}

		return choices[picker.cursor], nil
	}

	labels := make([]string, len(choices))

	for index, choice := range choices {
		labels[index] = string(choice)
	}

	fmt.Fprintf(view.output, "%sClient (%s): ", margin, strings.Join(labels, ", "))

	answer, err := reader.readLine(ctx)
	if err != nil {
		return "", fmt.Errorf("read client selection: %w", err)
	}

	return client.ID(strings.TrimSpace(answer)), ctx.Err()
}

type clientPicker struct {
	view    *presenter
	choices []client.ID
	cursor  int
	chosen  bool
	closed  bool
}

func (picker clientPicker) Init() tea.Cmd { return nil }

func (picker clientPicker) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := message.(tea.KeyPressMsg)
	if !ok {
		return picker, nil
	}

	switch key.String() {
	case "up", "k", "shift+tab":
		picker.cursor = (picker.cursor + len(picker.choices) - 1) % len(picker.choices)
	case "down", "j", "tab":
		picker.cursor = (picker.cursor + 1) % len(picker.choices)
	case "enter":
		picker.chosen, picker.closed = true, true

		return picker, tea.Quit
	case "esc", "q", "ctrl+c", "ctrl+d":
		picker.closed = true

		return picker, tea.Quit
	}

	return picker, nil
}

// View leaves nothing behind once closed; the command header names the choice.
func (picker clientPicker) View() tea.View {
	if picker.closed {
		return tea.NewView("")
	}

	view := picker.view
	content := "\n" + margin + view.styled(view.strong, "Which AI client do you use?") + "\n\n"
	nameWidth := 0

	for _, choice := range picker.choices {
		nameWidth = max(nameWidth, len(clientName(choice)))
	}

	for index, choice := range picker.choices {
		cursor, name := "  ", fmt.Sprintf("%-*s", nameWidth, clientName(choice))

		if index == picker.cursor {
			cursor, name = view.styled(view.accent, "› "), view.styled(view.strong, name)
		}

		content += margin + cursor + name + view.styled(view.muted, "  "+string(choice)) + "\n"
	}

	return tea.NewView(content + "\n" + margin + view.styled(view.muted, "↑/↓ move · enter select · esc cancel") + "\n")
}
