package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/dominikbraun/openlune/internal/credentialstore"
)

func runSecret(ctx context.Context, args []string, options Options) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(options.Output, "Usage: openlune secret set NAME | openlune secret delete NAME\nSet reads one line from a terminal with echo disabled and replaces an existing value. Empty values are supported.")
		return 0
	}

	// Do not echo rejected arguments: an accidental value argument is sensitive.
	if len(args) != 2 || args[0] != "set" && args[0] != "delete" || !credentialstore.ValidName(args[1]) {
		fmt.Fprintln(options.ErrorOutput, "Usage: openlune secret set NAME | openlune secret delete NAME; names must be nonempty UTF-8 without control characters")
		return 2
	}

	operation, name := args[0], args[1]
	secrets := options.Secrets
	if secrets == nil {
		secrets = credentialstore.OS{}
	}

	fail := func(err error) int {
		fmt.Fprintf(options.ErrorOutput, "openlune secret %s %q: %s\n", operation, name, credentialstore.SafeError(err))
		return 1
	}

	if ctx.Err() != nil {
		fmt.Fprintln(options.ErrorOutput, "openlune secret: canceled")
		return 1
	}

	if operation == "delete" {
		if err := secrets.Delete(name); err != nil {
			return fail(err)
		}

		fmt.Fprintf(options.ErrorOutput, "Deleted secret %q.\n", name)
		return 0
	}

	read := options.ReadSecret
	// Bubble Tea reads these process-wide switches before creating its input
	// reader. Refuse tracing rather than allow credential keystrokes onto disk.
	debug, _ := strconv.ParseBool(os.Getenv("TEA_DEBUG"))
	if os.Getenv("TEA_TRACE") != "" || debug {
		fmt.Fprintln(options.ErrorOutput, "openlune secret set: disable TEA_TRACE and TEA_DEBUG before entering a credential; no value stored")
		return 1
	}

	if !options.Interactive {
		fmt.Fprintln(options.ErrorOutput, "openlune secret set requires hidden terminal input; run it in a terminal without a value argument or pipe")
		return 1
	}

	if read == nil {
		input, ok := options.Input.(*os.File)
		if !ok || !term.IsTerminal(input.Fd()) {
			fmt.Fprintln(options.ErrorOutput, "openlune secret set requires hidden terminal input")
			return 1
		}

		read = func() ([]byte, error) { return readSecret(ctx, input, options.ErrorOutput) }
	}

	value, err := read()
	fmt.Fprintln(options.ErrorOutput)
	defer clear(value)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintln(options.ErrorOutput, "openlune secret set: canceled; no value stored")
		} else {
			fmt.Fprintln(options.ErrorOutput, "openlune secret set: could not read hidden terminal input; no value stored")
		}
		return 1
	}

	if ctx.Err() != nil {
		fmt.Fprintln(options.ErrorOutput, "openlune secret set: canceled; no value stored")
		return 1
	}

	if !utf8.Valid(value) || strings.ContainsRune(string(value), '\x00') {
		fmt.Fprintln(options.ErrorOutput, "openlune secret set: value must contain UTF-8 without NUL; no value stored")
		return 1
	}

	if err := secrets.Set(name, string(value)); err != nil {
		return fail(err)
	}

	fmt.Fprintf(options.ErrorOutput, "Stored secret %q.\n", name)
	return 0
}

// Bubble Tea owns terminal modes, the prompt and cancelable input. Rendering
// only the prompt keeps values hidden; all terminal output belongs to stderr.
func readSecret(ctx context.Context, input *os.File, output io.Writer) ([]byte, error) {
	field := textinput.New()
	field.EchoMode = textinput.EchoNone
	field.Focus()
	program := tea.NewProgram(secretInput{field: field},
		tea.WithInput(input),
		tea.WithOutput(output),
		tea.WithContext(ctx),
		tea.WithoutSignalHandler(),
	)
	result, err := program.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if err != nil {
		return nil, err
	}

	answer := result.(secretInput)
	if !answer.accepted {
		return nil, context.Canceled
	}

	return []byte(answer.field.Value()), nil
}

type secretInput struct {
	field    textinput.Model
	accepted bool
}

func (model secretInput) Init() tea.Cmd { return nil }

func (model secretInput) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := message.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "enter":
			model.accepted = true
			return model, tea.Quit
		case "ctrl+c", "ctrl+d":
			return model, tea.Quit
		}
	}

	var command tea.Cmd
	model.field, command = model.field.Update(message)
	return model, command
}

func (secretInput) View() tea.View {
	return tea.NewView("Paste secret value (input hidden), then press Enter:\n> ")
}
