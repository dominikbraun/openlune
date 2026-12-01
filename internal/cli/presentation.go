package cli

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// Terminal describes one output stream. The executable detects these values;
// rendering does not inspect process streams or environment variables. Zero
// values select plain, unanimated output with an 80-column layout.
type Terminal struct {
	IsTerminal bool
	Width      int
	Profile    colorprofile.Profile
}

// Every line starts at margin. Resources form a tree whose stem carries the
// text each resource owns; file lists and help indent by detailIndent.
const (
	margin       = "  "
	detailIndent = "      "
)

type presenter struct {
	details  bool
	output   io.Writer
	terminal Terminal
	accent   lipgloss.Style
	strong   lipgloss.Style
	muted    lipgloss.Style
	success  lipgloss.Style
	warning  lipgloss.Style
	failure  lipgloss.Style
}

func newPresenter(output io.Writer, terminal Terminal, colorMode string, plain bool) *presenter {
	if terminal.Width <= 0 {
		terminal.Width = 80
	}

	if !terminal.IsTerminal {
		terminal.Profile = colorprofile.NoTTY
	}

	switch colorMode {
	case "always":
		terminal.Profile = colorprofile.TrueColor
	case "never":
		terminal.Profile = colorprofile.ASCII
	}

	if plain {
		terminal.IsTerminal = false
		terminal.Profile = colorprofile.NoTTY
	}

	return &presenter{
		output: &colorprofile.Writer{
			Forward: output,
			Profile: terminal.Profile,
		},
		terminal: terminal,
		accent:   lipgloss.NewStyle().Foreground(lipgloss.Color("#8785DB")).Bold(true),
		strong:   lipgloss.NewStyle().Bold(true),
		muted:    lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
		success:  lipgloss.NewStyle().Foreground(lipgloss.Color("2")),
		warning:  lipgloss.NewStyle().Foreground(lipgloss.Color("3")),
		failure:  lipgloss.NewStyle().Foreground(lipgloss.Color("1")),
	}
}

func (p *presenter) styled(style lipgloss.Style, text string) string {
	if p.terminal.Profile <= colorprofile.ASCII {
		return text
	}

	return style.Render(text)
}

// line prints trusted text whose declaration content is already escaped.
// Wrapped text continues below its first cell, never below the prefix.
func (p *presenter) line(prefix, text string) {
	p.hang(prefix, strings.Repeat(" ", ansi.StringWidth(prefix)), text)
}

var styleSequence = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// hang prints text after first and continues wrapped lines after rest, which
// occupies the same cells. A style still open at a line break is closed and
// reopened around rest, so a styled prefix cannot end it early.
func (p *presenter) hang(first, rest, text string) {
	prefix, open := first, ""

	for _, line := range wrap(text, max(1, p.terminal.Width-ansi.StringWidth(first))) {
		line = open + line

		for _, sequence := range styleSequence.FindAllString(line, -1) {
			open = sequence

			if sequence == "\x1b[m" || sequence == "\x1b[0m" {
				open = ""
			}
		}

		if open != "" {
			line += "\x1b[m"
		}

		fmt.Fprintln(p.output, prefix+line)
		prefix = rest
	}
}

// wrap breaks text at spaces only, keeping flags, paths and commands intact
// where a hyphen-aware wrapper would split them. A word wider than the line
// is split by cells.
func wrap(text string, width int) []string {
	var lines []string
	line := ""

	for index, word := range strings.Split(text, " ") {
		if index != 0 && ansi.StringWidth(line)+1+ansi.StringWidth(word) <= width {
			line += " " + word

			continue
		}

		if index != 0 {
			lines = append(lines, line)
		}

		pieces := strings.Split(ansi.Hardwrap(word, width, true), "\n")
		lines = append(lines, pieces[:len(pieces)-1]...)
		line = pieces[len(pieces)-1]
	}

	return append(lines, line)
}

func (p *presenter) blank() {
	fmt.Fprintln(p.output)
}

func (p *presenter) mark(symbol string, style lipgloss.Style, message string) {
	p.line(margin+p.styled(style, symbol)+" ", terminalText(message))
}

func (p *presenter) note(message string) {
	p.mark("!", p.warning, message)
}

func (p *presenter) problem(message string) {
	p.mark("✗", p.failure, message)
}

func (p *presenter) done(message string) {
	p.mark("✓", p.success, message)
}

func (p *presenter) hint(message string) {
	p.line(margin, p.styled(p.muted, terminalText(message)))
}

func (p *presenter) section(title string) {
	p.blank()
	p.line(margin, p.styled(p.strong, title))
}

// header names the command and the choices it runs with: the clients it
// covers, and the directory and manifest when they differ from the defaults.
func (p *presenter) header(command string, result planning.Result, directory, manifestPath string) {
	choices := []string{clientNames(result)}

	if directory != "" && directory != "." {
		choices = append(choices, directory)
	}

	if manifestPath != "" && (p.details || manifestPath != manifest.DefaultPath) {
		choices = append(choices, manifestPath)
	}

	p.blank()
	p.line(margin, p.styled(p.accent, "OpenLune")+" "+command+p.styled(p.muted, " · "+terminalText(strings.Join(choices, " · "))))
}

// covered lists a plan's client results in run order, each with the MCP plan
// the run's clients share.
func covered(result planning.Result) []planning.Result {
	if result.Clients == nil {
		return []planning.Result{result}
	}

	clients := slices.Clone(result.Clients)

	for index := range clients {
		clients[index].MCP = result.MCP
	}

	return clients
}

// clientNames names the clients a plan covers, as in "Claude Code and Grok Build".
func clientNames(result planning.Result) string {
	var names []string

	for _, setup := range covered(result) {
		names = append(names, clientName(setup.Client))
	}

	if len(names) == 1 {
		return names[0]
	}

	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func clientName(id client.ID) string {
	switch id {
	case client.Copilot:
		return "GitHub Copilot"
	case client.ClaudeCode:
		return "Claude Code"
	case client.Codex:
		return "Codex"
	case client.Antigravity:
		return "Antigravity"
	case client.GrokBuild:
		return "Grok Build"
	default:
		return string(id)
	}
}

// shellPlain matches paths every shell reads as one literal word.
var shellPlain = regexp.MustCompile(`^[A-Za-z0-9_./-]*$`)

// next suggests the apply command for the reviewed choices, on one line so it
// can be copied. Shells quote differently, so a path that needs quoting is
// named by its option instead of written into a command.
func (p *presenter) next(directory, manifestPath string) {
	command := "openlune apply"
	var options []string

	if directory != "" && directory != "." {
		command += " --directory " + directory
		options = append(options, "--directory")
	}

	if manifestPath != "" && manifestPath != manifest.DefaultPath {
		command += " --manifest " + manifestPath
		options = append(options, "--manifest")
	}

	p.blank()

	if !shellPlain.MatchString(directory + manifestPath) {
		p.hint("Next: run openlune apply with the " + strings.Join(options, " and ") + " shown above, quoted for your shell.")

		return
	}

	fmt.Fprintln(p.output, margin+p.styled(p.muted, "Next: ")+command)
}

// changes lists every file apply would write, with its diff.
func (p *presenter) changes(result planning.Result) {
	if len(result.Changes) == 0 && !result.OwnershipChanged {
		return
	}

	p.section("Files")

	for index, change := range result.Changes {
		if index != 0 {
			p.blank()
		}

		symbol, style := "+", p.success

		switch change.Action {
		case "update":
			symbol, style = "~", p.warning
		case "remove":
			symbol, style = "-", p.failure
		}

		p.line(margin+p.styled(style, symbol)+" ", terminalText(change.File.Path))

		// Skill files carry execute intent; show it when it is set or changes.
		if after := change.After.Executable; after != nil && (*after || change.Before.Executable != nil && *change.Before.Executable != *after) {
			executable := "not executable"
			if *after {
				executable = "executable"
			}

			p.line(detailIndent, p.styled(p.muted, executable))
		}

		if change.File.Resource.Kind == spec.SkillKind && (binary(change.Before.Content) || binary(change.After.Content)) {
			p.binarySkillChange(change.Before, change.After)
		} else {
			p.diff(change.Before.Content, change.After.Content)
		}
	}

	if result.OwnershipChanged {
		p.line(margin+p.styled(p.warning, "~")+" ", planning.OwnershipPath+p.styled(p.muted, "  client ownership"))
	}
}

func binary(content []byte) bool {
	return !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0
}

// diff shows all changed lines in one hunk. It omits the common prefix and
// suffix, escapes source controls, and leaves source bytes unchanged.
func (p *presenter) diff(beforeContent, afterContent []byte) {
	before := strings.SplitAfter(string(beforeContent), "\n")
	after := strings.SplitAfter(string(afterContent), "\n")
	prefix := 0

	for prefix < len(before) && prefix < len(after) && before[prefix] == after[prefix] {
		prefix++
	}

	beforeEnd, afterEnd := len(before), len(after)

	for beforeEnd > prefix && afterEnd > prefix && before[beforeEnd-1] == after[afterEnd-1] {
		beforeEnd--
		afterEnd--
	}

	for _, group := range []struct {
		marker string
		lines  []string
		style  lipgloss.Style
	}{
		{
			marker: "-",
			lines:  before[prefix:beforeEnd],
			style:  p.failure,
		},
		{
			marker: "+",
			lines:  after[prefix:afterEnd],
			style:  p.success,
		},
	} {
		for _, line := range group.lines {
			if line == "" {
				continue
			}

			fmt.Fprintln(p.output, detailIndent+p.styled(group.style, group.marker+terminalText(strings.TrimSuffix(line, "\n"))))

			if !strings.HasSuffix(line, "\n") {
				fmt.Fprintln(p.output, detailIndent+p.styled(p.muted, "\\ No newline at end of file"))
			}
		}
	}
}

func count(number int, noun string) string {
	if number == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(number) + " " + noun + "s"
}
