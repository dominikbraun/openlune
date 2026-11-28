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
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/releasecheck"
	"github.com/dominikbraun/openlune/internal/selection"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
	"github.com/dominikbraun/openlune/internal/verification"
)

type Application interface {
	Plan(context.Context, planning.Request) (planning.Result, error)
	Apply(context.Context, application.Request) (application.Result, error)
	Verify(context.Context, verification.Request) (verification.Result, error)
	Check(context.Context, planning.CheckRequest) ([]planning.ClientCheck, error)
}

// Options supplies caller-owned streams and whether prompts are permitted.
// Output and ErrorOutput are required. Reviews and outcomes go to Output;
// progress and failures go to ErrorOutput, as do prompts unless only Output is
// a terminal. A nil Input behaves as EOF. Terminal descriptions control
// presentation independently of permission to prompt.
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
	// InstallationStorage locates managed installations. Nil selects each
	// checkout's own storage.
	InstallationStorage mcp.StorageLocator
	// ReadSecret, when supplied, must read hidden terminal input without echo.
	ReadSecret func() ([]byte, error)
	// Version identifies the running build for the version command.
	Version string
	// ReleaseCheck, when supplied, lets a successful plan, apply or verify
	// report a newer release on a terminal ErrorOutput. Nil disables the check.
	ReleaseCheck *releasecheck.Checker
}

// Run handles a command relative to the supplied invocation directory. A
// configuration command can select another repository root with --directory.
// It does not change the process working directory.
func Run(ctx context.Context, args []string, invocationDirectory string, app Application, options Options) (exitCode int) {
	stdout, stderr := options.Output, options.ErrorOutput

	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		newPresenter(stdout, options.OutputTerminal, "auto", false).help()

		return 0
	}

	command := args[0]

	if command == "version" {
		if len(args) != 1 {
			fmt.Fprintf(stderr, "openlune version: unexpected argument %q; run openlune --help\n", terminalText(args[1]))

			return 2
		}

		fmt.Fprintln(stdout, options.Version)

		return 0
	}

	if command == "secret" {
		return runSecret(ctx, args[1:], options)
	}

	if command == "mcp" {
		return runMCP(ctx, args[1:], invocationDirectory, options)
	}

	if command != "plan" && command != "apply" && command != "verify" && command != "check" {
		fmt.Fprintf(stderr, "openlune: unknown command %q; run openlune --help\n", command)

		return 2
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {}
	var directory string
	flags.StringVar(&directory, "directory", ".", "")
	flags.StringVar(&directory, "C", ".", "")
	manifestPath := flags.String("manifest", "", "")
	clientID, details := new(string), new(bool)
	colorMode := flags.String("color", "auto", "")
	plain := flags.Bool("plain", false, "")
	var yes, deviate bool
	var initializationFlags initializationOptions

	// Check covers every client and has one fixed, compact report.
	if command != "check" {
		flags.StringVar(clientID, "client", "", "")
		flags.BoolVar(details, "details", false, "")
	}

	if command == "apply" {
		flags.BoolVar(&yes, "yes", false, "")
		flags.BoolVar(&deviate, "deviate", false, "")
		flags.Func("retry-init", "", func(id string) error {
			return initializationFlags.add(id, initialization.Retry)
		})
		flags.Func("rerun-init", "", func(id string) error {
			return initializationFlags.add(id, initialization.Rerun)
		})
	}

	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			newPresenter(stdout, options.OutputTerminal, "auto", false).help()

			return 0
		}

		fmt.Fprintln(stderr, "Run openlune --help for usage.")

		return 2
	}

	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "openlune %s: unexpected argument %q; run openlune --help\n", command, terminalText(flags.Arg(0)))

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

	// Check promises a result from the manifest alone: no request, no state.
	if options.ReleaseCheck != nil && options.ErrorTerminal.IsTerminal && command != "check" {
		// The notice follows only a command that succeeded, so it never buries
		// a problem the contributor has to act on.
		defer func() {
			if exitCode != 0 || ctx.Err() != nil {
				return
			}

			display.close()

			if latest := options.ReleaseCheck.Newer(ctx); latest != "" {
				diagnostics.releaseNotice(options.ReleaseCheck.Version, latest)
			}
		}()
	}

	// Prompts stay out of redirected review output, but must remain visible
	// when only the review stream reaches a terminal.
	prompts := diagnostics
	if !options.ErrorTerminal.IsTerminal && options.OutputTerminal.IsTerminal {
		prompts = view
	}

	fail := func(err error) int {
		display.close()
		diagnostics.blank()
		diagnostics.problem(err.Error())

		return 1
	}

	repositoryRoot, err := resolveProjectDirectory(invocationDirectory, directory)
	if err != nil {
		return fail(err)
	}

	if command == "check" {
		checks, err := app.Check(ctx, planning.CheckRequest{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   *manifestPath,
		})
		if err != nil {
			return fail(err)
		}

		if !view.checks(checks) {
			return 1
		}

		return 0
	}

	reader := &promptReader{input: options.Input}
	defer reader.close()

	resolver := selection.Resolver{
		Store:     state.FileSelectionStore{},
		Manifests: manifest.FileLoader{},
	}

	if options.Interactive && command != "verify" {
		resolver.Prompt = func(ctx context.Context, choices []client.ID) (client.ID, error) {
			id, err := chooseClient(ctx, prompts, reader, choices)
			if err == nil && id.Valid() {
				prompts.hint("Using " + clientName(id) + " for this checkout; pass --client to switch.")
			}

			return id, err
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
		// Without a prompt, one blank line leads from the reviewed plan into the
		// first line apply reports. Printing it then keeps a failed apply from
		// ending its output on an empty line.
		leadIn := func() {}
		initializerLogs := &initializerOutput{
			view:    diagnostics,
			details: *details,
			leadIn:  func() { leadIn() },
		}
		var reviewed planning.Result
		result, err := app.Apply(ctx, application.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   chosen.ManifestPath,
			Client:         chosen.Client,
			Progress: func(event application.ProvisioningProgress) {
				leadIn()
				display.observe(event)
			},
			InitializationDecisions: initializationFlags.decisions,
			InitializerOutput:       initializerLogs,
			InitializerErrorOutput:  initializerLogs,
			InitializerFinished:     func(err error) { initializerLogs.flush(err != nil) },
			Confirm: func(ctx context.Context, result planning.Result) (bool, error) {
				reviewed = result
				display.close()
				view.plan(command, directory, chosen.ManifestPath, result)
				unaccepted := len(result.UnacceptedDeviations)

				if deviate {
					unaccepted = 0
				}

				if unaccepted != 0 && (yes || !options.Interactive) {
					need := " needs"
					if unaccepted != 1 {
						need = " need"
					}

					return false, fmt.Errorf("%s acceptance (%s); review the plan above, then confirm in a terminal or pass --yes --deviate", count(unaccepted, "deviation")+need, strings.Join(deviatingResources(result.UnacceptedDeviations), ", "))
				}

				// Nothing to write, install or run leaves nothing to approve.
				if !pendingWork(result) {
					return true, ctx.Err()
				}

				if yes {
					leadIn = sync.OnceFunc(view.blank)

					return true, ctx.Err()
				}

				if !options.Interactive {
					return false, fmt.Errorf("apply needs confirmation; run it in a terminal or pass --yes")
				}

				question := "Apply this setup?"
				if unaccepted != 0 {
					question = "Accept " + count(unaccepted, "deviation") + " and apply?"
				}

				fmt.Fprint(prompts.output, "\n"+margin+prompts.styled(prompts.strong, question)+prompts.styled(prompts.muted, " [y/N] "))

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

		if pendingWork(reviewed) {
			leadIn()
			view.done("Setup applied for " + clientNames(reviewed) + ".")

			if summary := applySummary(result); *details && summary != "" {
				view.hint(summary)
			}

			for _, setup := range covered(reviewed) {
				if slices.ContainsFunc(view.entries(setup), func(item entry) bool { return item.resource.Kind == spec.MCPKind && item.changes() }) {
					view.hint(connectionCheck(setup.Client))
				}
			}
		}

		view.credentialNotice(reviewed, options.Secrets)

	case "verify":
		result, err := app.Verify(ctx, verification.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   chosen.ManifestPath,
			Client:         chosen.Client,
		})
		if err != nil {
			return fail(err)
		}

		view.header(command, result.Environment, directory, chosen.ManifestPath)

		if !view.verification(result) {
			return 1
		}
	}

	return 0
}

func applySummary(result application.Result) string {
	var parts []string

	for _, part := range []struct {
		number int
		noun   string
		suffix string
	}{
		{
			number: result.Changed,
			noun:   "file",
			suffix: " written",
		},
		{
			number: result.Removed,
			noun:   "file",
			suffix: " removed",
		},
		{
			number: result.Installed,
			noun:   "installation",
		},
		{
			number: result.Initialized,
			noun:   "initializer",
			suffix: " run",
		},
		{
			number: result.InitializationReused,
			noun:   "initialization",
			suffix: " reused",
		},
	} {
		if part.number != 0 {
			parts = append(parts, count(part.number, part.noun)+part.suffix)
		}
	}

	if result.OwnershipChanged {
		parts = append(parts, "client ownership updated")
	}

	return strings.Join(parts, " · ")
}

// connectionCheck says where the client reports MCP connections. The client,
// not apply, starts local servers, connects to HTTP servers and signs in.
func connectionCheck(id client.ID) string {
	switch id {
	case client.ClaudeCode:
		return "Run /mcp in Claude Code to check the server connections."
	case client.Cursor:
		return "Open Tools & MCP in Cursor's settings to check the server connections."
	default:
		return "Check the MCP server connections in " + clientName(id) + "."
	}
}

// releaseNotice names the newer release and the install command for the host,
// which replaces the existing binary. It cannot tell how OpenLune was installed,
// so it also links to the releases for manual downloads.
func (p *presenter) releaseNotice(running, latest string) {
	install := "curl -fsSL https://openlune.io/install.sh | bash"
	if runtime.GOOS == "windows" {
		install = "irm https://openlune.io/install.ps1 | iex"
	}

	p.blank()
	p.note("OpenLune " + latest + " is available; you are running " + running + ". To update, run:")
	// Wrapping would split the pipeline across lines and break copy-paste.
	fmt.Fprintln(p.output, margin+margin+p.styled(p.strong, install))
	p.line(margin+margin, p.styled(p.muted, "or download it from https://github.com/dominikbraun/openlune/releases/latest"))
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
		fmt.Fprintln(options.ErrorOutput, "openlune mcp run: pass --server <id> and no other arguments")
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

	err := (mcp.Runner{
		Secrets: options.Secrets,
		Storage: options.InstallationStorage,
	}).Run(ctx, *root, *id, options.Input, options.Output, options.ErrorOutput)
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
