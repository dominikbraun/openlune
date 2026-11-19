// Package cli handles arguments, contributor selection, review, and exit status.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/selection"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
	"github.com/dominikbraun/openlune/internal/verification"
)

type Application interface {
	Plan(context.Context, planning.Request) (planning.Result, error)
	Apply(context.Context, application.Request) (application.Result, error)
	Verify(context.Context, verification.Request) (verification.Result, error)
}

// Options supplies caller-owned streams and whether prompts are permitted.
// Output and ErrorOutput are required. A nil Input behaves as EOF. Terminal
// descriptions control presentation independently of permission to prompt.
// Cancellation interrupts file input without closing it. For other readers,
// callers must unblock any pending Read after cancellation before reusing Input.
type Options struct {
	Input          io.Reader
	Output         io.Writer
	ErrorOutput    io.Writer
	Interactive    bool
	OutputTerminal Terminal
	ErrorTerminal  Terminal
	Secrets        credentialstore.Store
	// ReadSecret, when supplied, must read hidden terminal input without echo.
	ReadSecret func() ([]byte, error)
}

// Run handles a command relative to the supplied invocation directory. A
// configuration command can select another repository root with --directory.
// It does not change the process working directory.
func Run(ctx context.Context, args []string, invocationDirectory string, app Application, options Options) int {
	stdout, stderr := options.Output, options.ErrorOutput

	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		view := newPresenter(stdout, options.OutputTerminal, "auto", false)
		view.heading("help")
		fmt.Fprintln(view.output, "Usage: openlune <command> [options]")
		view.section("Commands")
		view.field("plan", "Preview configuration and declared MCP work offline")
		view.field("apply", "Review and apply; may install MCP tools and run initialization")
		view.field("verify", "Check managed configuration and installations offline")
		view.field("mcp run", "Launch a saved local stdio server without downloads")
		view.field("secret set/delete", "Store or delete a named credential in your OS credential store")
		view.section("Configuration options")
		view.field("--directory, -C", "Target project directory (default: current directory)")
		view.field("--client", "copilot, claude-code, codex, antigravity, or cursor; no automatic default")
		view.field("--manifest", "Repository-relative path (saved choice, otherwise: "+manifest.DefaultPath+")")
		view.field("--yes", "Approve reviewed apply operations without prompting")
		view.field("--deviate", "Accept the plan's deviations where the client cannot express a declaration")
		view.field("--retry-init", "Explicitly retry a failed/interrupted server initializer (repeatable)")
		view.field("--rerun-init", "Explicitly rerun a successful server initializer (repeatable)")
		view.field("--color", "auto, always, never (default: auto)")
		view.field("--details", "Show file diffs, native mappings and compatibility details")
		view.field("--plain", "Disable styling and animation")
		fmt.Fprintln(view.output, "\nRun openlune <command> --help for command options.")

		return 0
	}

	command := args[0]

	if command == "secret" {
		return runSecret(ctx, args[1:], options)
	}

	if command == "mcp" {
		return runMCP(ctx, args[1:], invocationDirectory, options)
	}

	if command != "plan" && command != "apply" && command != "verify" {
		fmt.Fprintf(stderr, "openlune: unknown command %q; run openlune --help\n", command)

		return 2
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	var directory string
	flags.StringVar(&directory, "directory", ".", "target project directory, relative to the invocation directory or absolute")
	flags.StringVar(&directory, "C", ".", "alias for --directory")
	manifestPath := flags.String("manifest", "", "repository-relative manifest (saved choice, otherwise: "+manifest.DefaultPath+")")
	clientID := flags.String("client", "", "copilot, claude-code, codex, antigravity, or cursor (no automatic default)")
	colorMode := flags.String("color", "auto", "color output: auto, always, never")
	details := flags.Bool("details", false, "show file diffs, native mappings and compatibility details")
	plain := flags.Bool("plain", false, "disable styling and animation")
	var yes, deviate bool
	var initializationFlags initializationOptions

	if command == "apply" {
		flags.BoolVar(&yes, "yes", false, "approve the reviewed operations without an interactive prompt")
		flags.BoolVar(&deviate, "deviate", false, "accept the plan's deviations where the client cannot express a declaration")
		flags.Func("retry-init", "retry failed/interrupted initialization for this server ID (repeatable)", func(id string) error {
			return initializationFlags.add(id, initialization.Retry)
		})
		flags.Func("rerun-init", "rerun successful initialization for this server ID (repeatable)", func(id string) error {
			return initializationFlags.add(id, initialization.Rerun)
		})
	}

	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return 2
	}

	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "unexpected arguments")

		return 2
	}

	if *colorMode != "auto" && *colorMode != "always" && *colorMode != "never" {
		fmt.Fprintln(stderr, "--color must be auto, always, or never")

		return 2
	}

	view := newPresenter(stdout, options.OutputTerminal, *colorMode, *plain)
	view.details = *details
	diagnostics := newPresenter(stderr, options.ErrorTerminal, *colorMode, *plain)
	display := newProgressDisplay(ctx, diagnostics)
	defer display.close()

	fail := func(err error) int {
		display.close()
		fmt.Fprintf(diagnostics.output, "%s %s: %s\n", diagnostics.styled(diagnostics.failure, "openlune"), command, terminalText(err.Error()))

		return 1
	}

	repositoryRoot, err := resolveProjectDirectory(invocationDirectory, directory)
	if err != nil {
		return fail(err)
	}

	reader := promptReader{input: options.Input}
	defer reader.close()

	resolver := selection.Resolver{Store: state.FileSelectionStore{}}

	if options.Interactive && command != "verify" {
		resolver.Prompt = func(ctx context.Context, choices []client.ID) (client.ID, error) {
			labels := make([]string, len(choices))

			for index, choice := range choices {
				labels[index] = string(choice)
			}

			fmt.Fprintf(view.output, "Choose client (%s): ", strings.Join(labels, ", "))
			answer, err := reader.readLine(ctx)
			if err != nil {
				return "", fmt.Errorf("read client selection: %w", err)
			}

			return client.ID(strings.TrimSpace(answer)), ctx.Err()
		}
	}

	chosen, err := resolver.Resolve(ctx, selection.Request{
		RepositoryRoot:   repositoryRoot,
		ExplicitClient:   client.ID(*clientID),
		ExplicitManifest: *manifestPath,
		ReadOnly:         command == "verify",
	})
	if err != nil {
		return fail(err)
	}

	switch command {
	case "plan":
		result, err := app.Plan(ctx, planning.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   chosen.ManifestPath,
			Client:         chosen.Client,
		})
		if err != nil {
			return fail(err)
		}

		view.plan(command, directory, chosen.ManifestPath, result)

	case "apply":
		initializerLogs := &initializerOutput{
			view:    diagnostics,
			details: *details,
		}
		mcpServers := 0
		result, err := app.Apply(ctx, application.Request{
			RepositoryRoot:          repositoryRoot,
			ManifestPath:            chosen.ManifestPath,
			Client:                  chosen.Client,
			Progress:                display.observe,
			InitializationDecisions: initializationFlags.decisions,
			InitializerOutput:       initializerLogs,
			InitializerErrorOutput:  initializerLogs,
			InitializerFinished:     func(err error) { initializerLogs.flush(err != nil) },
			Confirm: func(ctx context.Context, result planning.Result) (bool, error) {
				mcpServers = len(result.MCP.Servers)
				display.close()
				view.plan(command, directory, chosen.ManifestPath, result)
				question := "Proceed? [y/N] "
				unaccepted := len(result.UnacceptedDeviations)

				if deviate {
					unaccepted = 0
				}

				if unaccepted != 0 {
					if yes || !options.Interactive {
						return false, fmt.Errorf("%d deviation(s) need acceptance (%s); review them in the plan, then confirm interactively or pass --yes --deviate", unaccepted, strings.Join(deviatingResources(result.UnacceptedDeviations), ", "))
					}

					question = fmt.Sprintf("Accept %d deviation(s) and proceed? [y/N] ", unaccepted)
				}

				if yes {
					return true, ctx.Err()
				}

				if !options.Interactive {
					return false, fmt.Errorf("noninteractive apply requires --yes")
				}

				fmt.Fprint(view.output, view.styled(view.accent, question))
				answer, err := reader.readLine(ctx)
				if err != nil {
					return false, fmt.Errorf("read confirmation: %w", err)
				}

				answer = strings.ToLower(strings.TrimSpace(answer))

				return answer == "y" || answer == "yes", ctx.Err()
			},
		})
		if err != nil {
			return fail(err)
		}

		if *details {
			style := view.success

			if result.Changed == 0 {
				style = view.muted
			}

			view.styledOutcome(fmt.Sprintf("Applied %d configuration change(s).", result.Changed), style)
		} else if result.Changed == 0 {
			view.styledOutcome("Declared environment configuration is unchanged.", view.muted)
		} else {
			view.outcome("Declared environment configuration applied.")
		}

		if *details && result.OwnershipChanged {
			fmt.Fprintln(view.output, "Client ownership updated.")
		}

		if result.Installed != 0 {
			if *details {
				fmt.Fprintf(view.output, "Installed %d environment(s).\n", result.Installed)
			} else {
				fmt.Fprintf(view.output, "Prepared dependencies: %d environment(s) installed.\n", result.Installed)
			}
		}

		if result.Initialized != 0 || result.InitializationReused != 0 {
			fmt.Fprintf(view.output, "Initialized %d MCP server(s); reused %d successful initialization(s).\n", result.Initialized, result.InitializationReused)
		}

		if mcpServers != 0 {
			view.mcpHandoff(chosen.Client)
		}
	case "verify":
		result, err := app.Verify(ctx, verification.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   chosen.ManifestPath,
			Client:         chosen.Client,
		})
		if err != nil {
			return fail(err)
		}

		view.heading(command)
		if directory != "." {
			view.field("Directory", directory)
		}

		view.field("Client", string(chosen.Client))
		view.environment(result.Environment)
		view.environmentNotices(result.Environment)

		if *details {
			view.technicalReview(result.Environment)
		}

		for _, finding := range result.Findings {
			label := string(finding.Resource.Kind)

			if finding.Resource.ID != "" {
				label += " " + finding.Resource.ID
			}

			if label == "" {
				label = "Environment configuration"
			}

			message := finding.Message

			if finding.Resource.Kind == spec.MCPLaunchKind {
				label = "MCP server configuration"
			}

			if *details {
				label = finding.Path
			} else if finding.Summary != "" {
				message = finding.Summary
			}

			view.problem(label + ": " + message)
		}

		if len(result.Findings) != 0 {
			return 1
		}

		view.outcome("Managed configuration matches declared inputs.")
		if len(result.Environment.MCP.Servers) != 0 {
			view.field("MCP status", "Apply writes configuration; the AI client starts local servers,")
			view.field("", "connects to HTTP servers and handles authentication.")
		}
	}

	return 0
}

func jsonText(value any) string {
	content, _ := json.Marshal(value)

	return string(content)
}

func resolveProjectDirectory(invocationDirectory, directory string) (string, error) {
	if directory == "" {
		return "", errors.New("project directory must not be empty")
	}

	repositoryRoot := directory
	if !filepath.IsAbs(repositoryRoot) {
		repositoryRoot = filepath.Join(invocationDirectory, directory)
	}

	repositoryRoot, err := filepath.Abs(repositoryRoot)
	if err != nil {
		return "", fmt.Errorf("resolve project directory %q: %w", directory, err)
	}

	directoryInfo, err := os.Stat(repositoryRoot)
	if err != nil {
		return "", fmt.Errorf("open project directory %q: %w", repositoryRoot, err)
	}

	if !directoryInfo.IsDir() {
		return "", fmt.Errorf("project directory %q is not a directory", repositoryRoot)
	}

	return repositoryRoot, nil
}

func runMCP(ctx context.Context, args []string, invocationDirectory string, options Options) int {
	if len(args) == 0 || args[0] != "run" {
		fmt.Fprintln(options.ErrorOutput, "Usage: openlune mcp run [--directory <project> | --root <absolute repository>] --server <id>")
		return 2
	}

	flags := flag.NewFlagSet("mcp run", flag.ContinueOnError)
	flags.SetOutput(options.ErrorOutput)
	root := flags.String("root", "", "absolute repository root saved by apply")
	id := flags.String("server", "", "saved MCP server resource ID (required; one stdio connection per server)")
	var directory string
	flags.StringVar(&directory, "directory", ".", "target project directory, relative to the invocation directory or absolute")
	flags.StringVar(&directory, "C", ".", "alias for --directory")

	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return 2
	}

	if flags.NArg() != 0 || *id == "" {
		fmt.Fprintln(options.ErrorOutput, "MCP launch requires --server, with no extra arguments; each stdio connection launches one server")
		return 2
	}

	var rootSet, directorySet bool
	flags.Visit(func(option *flag.Flag) {
		rootSet = rootSet || option.Name == "root"
		directorySet = directorySet || option.Name == "directory" || option.Name == "C"
	})

	if rootSet && directorySet {
		fmt.Fprintln(options.ErrorOutput, "use either --root or --directory/-C, not both")
		return 2
	}

	if !rootSet {
		resolvedRoot, err := resolveProjectDirectory(invocationDirectory, directory)
		if err != nil {
			fmt.Fprintf(options.ErrorOutput, "openlune mcp run: %s\n", terminalText(err.Error()))
			return 1
		}

		resolvedRoot, err = filepath.EvalSymlinks(resolvedRoot)
		if err != nil {
			fmt.Fprintf(options.ErrorOutput, "openlune mcp run: resolve project directory: %s\n", terminalText(err.Error()))
			return 1
		}

		*root = resolvedRoot
	}

	// The server's own exit status is the result, as if it had been launched
	// directly; the server owns any diagnostics about it.
	var exitError *exec.ExitError

	err := (mcp.Runner{Secrets: options.Secrets}).Run(ctx, *root, *id, options.Input, options.Output, options.ErrorOutput)
	if errors.As(err, &exitError) {
		if status, ok := exitError.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal())
		}

		return exitError.ExitCode()
	}

	if err != nil {
		fmt.Fprintf(options.ErrorOutput, "openlune mcp run: %s\n", terminalText(err.Error()))
		return 1
	}

	return 0
}

// Escape controls and format characters for review, retaining printable Unicode.
// Literal backslashes are escaped so they cannot mimic escaped source bytes.
func terminalText(value string) string {
	var escaped strings.Builder

	for _, character := range value {
		if character == '\\' || !strconv.IsPrint(character) {
			quoted := strconv.QuoteRune(character)
			escaped.WriteString(quoted[1 : len(quoted)-1])
		} else {
			escaped.WriteRune(character)
		}
	}

	return escaped.String()
}
