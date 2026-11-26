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

	"github.com/dominikbraun/openlune/internal/credentialstore"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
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
	view := newPresenter(options.ErrorOutput, options.ErrorTerminal, "auto", false)
	secrets := options.Secrets
	if secrets == nil {
		secrets = credentialstore.OS{}
	}

	// Every failure names the operation and credential, as store errors do.
	fail := func(reason string) int {
		view.problem(fmt.Sprintf("secret %s %q: %s", operation, name, reason))
		return 1
	}

	storeFailure := func(err error) int {
		return fail(credentialstore.SafeError(err).Error())
	}

	if ctx.Err() != nil {
		return fail("canceled")
	}

	if operation == "delete" {
		if err := secrets.Delete(name); err != nil {
			return storeFailure(err)
		}

		view.done(fmt.Sprintf("Deleted secret %q.", name))
		return 0
	}

	read := options.ReadSecret
	// Bubble Tea reads these process-wide switches before creating its input
	// reader. Refuse tracing rather than allow credential keystrokes onto disk.
	debug, _ := strconv.ParseBool(os.Getenv("TEA_DEBUG"))
	if os.Getenv("TEA_TRACE") != "" || debug {
		return fail("disable TEA_TRACE and TEA_DEBUG before entering a credential; no value stored")
	}

	if !options.Interactive {
		return fail("hidden terminal input is required; run it in a terminal without a value argument or pipe")
	}

	if read == nil {
		input, ok := options.Input.(*os.File)
		if !ok || !term.IsTerminal(input.Fd()) {
			return fail("hidden terminal input is required")
		}

		read = func() ([]byte, error) { return readSecret(ctx, input, options.ErrorOutput) }
	}

	value, err := read()
	fmt.Fprintln(options.ErrorOutput)
	defer clear(value)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return fail("canceled; no value stored")
		}

		return fail("could not read hidden terminal input; no value stored")
	}

	if ctx.Err() != nil {
		return fail("canceled; no value stored")
	}

	if !utf8.Valid(value) || strings.ContainsRune(string(value), '\x00') {
		return fail("value must contain UTF-8 without NUL; no value stored")
	}

	if err := secrets.Set(name, string(value)); err != nil {
		return storeFailure(err)
	}

	view.done(fmt.Sprintf("Stored secret %q.", name))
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
	return tea.NewView(margin + "Paste secret value (input hidden), then press Enter:\n" + margin + "› ")
}
