package cli

import (
	"context"
	"fmt"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dominikbraun/openlune/internal/application"
)

// progressDisplay owns a temporary renderer between paired application events.
// It never reads input. Stopping waits for terminal cleanup before other output,
// so confirmations and diagnostics cannot race animation or lose input bytes.
type progressDisplay struct {
	ctx     context.Context
	view    *presenter
	stop    func()
	animate bool
}

func newProgressDisplay(ctx context.Context, view *presenter) *progressDisplay {
	return &progressDisplay{
		ctx:     ctx,
		view:    view,
		animate: view.terminal.IsTerminal,
	}
}

func (d *progressDisplay) close() {
	if d.stop != nil {
		d.stop()
		d.stop = nil
	}
}

func (d *progressDisplay) observe(event application.ProvisioningProgress) {
	d.close()

	if event.Done {
		if event.Err != nil {
			d.view.problem("Installing MCP server " + event.ServerID + " failed")
		} else {
			d.view.done("Installed MCP server " + event.ServerID + position(event.Completed, event.Total))
		}

		return
	}

	label := "Installing MCP server " + terminalText(event.ServerID) + position(event.Completed+1, event.Total)

	if !d.animate {
		d.view.line(margin+d.view.styled(d.view.muted, "·")+" ", label)

		return
	}

	stop, finished := make(chan struct{}), make(chan error, 1)
	go func() {
		timer := time.NewTimer(150 * time.Millisecond)
		defer timer.Stop()

		select {
		case <-stop:
			finished <- nil
			return
		case <-d.ctx.Done():
			finished <- nil
			return
		case <-timer.C:
		}

		model := activityModel{
			spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(d.view.accent)),
			label:   label,
			width:   d.view.terminal.Width,
			stop:    stop,
		}
		program := tea.NewProgram(model,
			tea.WithInput(nil),
			tea.WithOutput(d.view.output),
			tea.WithContext(d.ctx),
			tea.WithColorProfile(d.view.terminal.Profile),
			tea.WithEnvironment([]string{}),
			tea.WithoutSignalHandler(),
			tea.WithWindowSize(d.view.terminal.Width, 2),
		)
		_, err := program.Run()
		finished <- err
	}()
	d.stop = func() {
		close(stop)

		if err := <-finished; err != nil && d.ctx.Err() == nil {
			d.animate = false
			d.view.note("Progress display unavailable; continuing with text output: " + err.Error())
		}
	}
}

// position numbers an installation only when apply runs several.
func position(number, total int) string {
	if total < 2 {
		return ""
	}

	return fmt.Sprintf(" (%d of %d)", number, total)
}

type activityFinished struct{}

type activityModel struct {
	spinner spinner.Model
	label   string
	width   int
	stop    <-chan struct{}
	done    bool
}

func (m activityModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, func() tea.Msg {
		<-m.stop
		return activityFinished{}
	})
}

func (m activityModel) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch message := message.(type) {
	case activityFinished:
		m.done = true

		return m, tea.Quit
	case tea.WindowSizeMsg:
		m.width = message.Width
	}

	var command tea.Cmd
	m.spinner, command = m.spinner.Update(message)

	return m, command
}

func (m activityModel) View() tea.View {
	if m.done {
		return tea.NewView("")
	}

	return tea.NewView(ansi.Hardwrap(margin+m.spinner.View()+" "+m.label, max(1, m.width), true))
}
