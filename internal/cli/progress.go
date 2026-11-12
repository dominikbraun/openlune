package cli

import (
	"context"
	"fmt"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
	label := operationLabel(event)

	if event.Done {
		marker, style := "OK", d.view.success

		if event.Err != nil {
			marker, style = "FAILED", d.view.failure
		}

		fmt.Fprintf(d.view.output, "%s  %s · %d/%d complete\n", d.view.styled(style, marker), label, event.Completed, event.Total)

		return
	}

	if !d.animate {
		fmt.Fprintf(d.view.output, "... %s · %d/%d complete\n", label, event.Completed, event.Total)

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
			spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot)),
			bar: progress.New(
				progress.WithColors(lipgloss.Color("#8785DB")),
				progress.WithoutPercentage(),
			),
			event: event,
			width: d.view.terminal.Width,
			stop:  stop,
		}
		program := tea.NewProgram(model,
			tea.WithInput(nil),
			tea.WithOutput(d.view.output),
			tea.WithContext(d.ctx),
			tea.WithColorProfile(d.view.terminal.Profile),
			tea.WithEnvironment([]string{}),
			tea.WithoutSignalHandler(),
			tea.WithWindowSize(d.view.terminal.Width, 4),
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

func operationLabel(event application.ProvisioningProgress) string {
	verb := "Resolving"

	if event.Operation == application.InstallOperation {
		verb = "Installing"
	}

	return verb + " MCP server " + terminalText(event.ServerID)
}

type activityFinished struct{}

type activityModel struct {
	spinner spinner.Model
	bar     progress.Model
	event   application.ProvisioningProgress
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

	label := m.spinner.View() + " " + operationLabel(m.event)
	unit := "recipes"

	if m.event.Operation == application.InstallOperation {
		unit = "environments"
	}

	count := fmt.Sprintf("%d/%d %s complete", m.event.Completed, m.event.Total, unit)
	content := ansi.Hardwrap(label, max(1, m.width), true) + "\n" + count
	barWidth := min(24, m.width-ansi.StringWidth(count)-3)

	if m.event.Total > 1 && barWidth >= 4 {
		m.bar.SetWidth(barWidth)
		content = ansi.Hardwrap(label, max(1, m.width), true) + "\n" + m.bar.ViewAs(float64(m.event.Completed)/float64(m.event.Total)) + " " + count
	}

	return tea.NewView(ansi.Hardwrap(content, max(1, m.width), true))
}
