package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/grokbuild"
	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/openlune"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/releasecheck"
	"github.com/dominikbraun/openlune/internal/verification"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	repositoryRoot, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: determine repository root: %v\n", err)
		return 1
	}

	registry, err := adapter.NewRegistry(
		copilot.Adapter{},
		claudecode.Adapter{},
		codex.Adapter{},
		antigravity.Adapter{},
		grokbuild.Adapter{},
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: %v\n", err)
		return 1
	}

	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: locate executable: %v\n", err)
		return 1
	}

	// Windows keeps installations in per-user state: nested package paths
	// below a checkout exceed its 260-character path limit.
	var installationStorage mcp.StorageLocator
	if runtime.GOOS == "windows" {
		installationStorage = func(string) (string, error) {
			state, err := userStateDirectory()
			if err != nil {
				return "", err
			}

			// Planning and installation must name storage by the same canonical path.
			if resolved, err := filepath.EvalSymlinks(state); err == nil {
				state = resolved
			} else if !errors.Is(err, os.ErrNotExist) {
				return "", err
			}

			return filepath.Join(filepath.Clean(state), "openlune"), nil
		}
	}

	planner := planning.Service{
		Loader:              manifest.FileLoader{},
		Registry:            registry,
		Executable:          executable,
		InstallationStorage: installationStorage,
	}
	app := &openlune.OpenLune{
		Planner: planner,
		Applier: application.Service{
			Planner: planner,
			ProvisionerFor: func(root string) (application.Provisioner, error) {
				root, err := filepath.EvalSymlinks(root)
				if err != nil {
					return nil, err
				}

				storage := mcp.Storage(root)
				if installationStorage != nil {
					storage, err = installationStorage(root)
					if err != nil {
						return nil, fmt.Errorf("locate installation storage: %w", err)
					}
				}

				downloader, err := mise.NewDownloader(storage, &http.Client{Timeout: 2 * time.Minute})
				if err != nil {
					return nil, err
				}

				integration, err := mise.NewClient(downloader.Ensure)
				if err != nil {
					return nil, err
				}

				state, err := userStateDirectory()
				if err != nil {
					return nil, fmt.Errorf("locate managed HOME storage: %w", err)
				}

				return provision.NewService(storage, filepath.Join(state, "openlune", "homes"), integration)
			},
		},
		Verifier: verification.Service{Planner: planner},
	}

	version := buildVersion()
	output := outputTerminal(os.Stdout)

	return cli.Run(ctx, os.Args[1:], repositoryRoot, app, cli.Options{
		Input:       os.Stdin,
		Output:      os.Stdout,
		ErrorOutput: os.Stderr,
		// The CLI asks on standard error, or on standard output when only
		// that is a terminal.
		Interactive:         term.IsTerminal(os.Stdin.Fd()) && (output.IsTerminal || showsPrompt(os.Stderr)),
		OutputTerminal:      output,
		ErrorTerminal:       outputTerminal(os.Stderr),
		Version:             version,
		InstallationStorage: installationStorage,
		ReleaseCheck:        releaseCheck(version),
	})
}

// releaseCheck asks GitHub for the latest release unless the contributor opted
// out, the command runs in CI, or there is no user state to remember the last
// check in. Like NO_COLOR, any nonempty value counts as set.
func releaseCheck(version string) *releasecheck.Checker {
	if os.Getenv("OPENLUNE_NO_UPDATE_CHECK") != "" || os.Getenv("CI") != "" {
		return nil
	}

	state, err := userStateDirectory()
	if err != nil {
		return nil
	}

	return &releasecheck.Checker{
		Version:   version,
		StatePath: filepath.Join(state, "openlune", "release-check"),
		URL:       releasecheck.GitHubLatestRelease,
		// The timeout bounds how long a finished command waits for the check.
		Client: &http.Client{Timeout: 2 * time.Second},
	}
}

// buildVersion reports the version the Go toolchain stamped into the binary:
// the release tag for a build from a clean tagged checkout, otherwise a
// pseudo-version naming the commit, with +dirty for uncommitted changes.
// Builds without version control information, such as go run, are "dev".
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}

	return info.Main.Version
}

// userStateDirectory locates persistent, machine-local user state. Tool state
// in managed HOMEs must survive cache cleanup and must not roam with Windows
// profiles. The Unix default also avoids the space in macOS Application Support,
// which breaks unquoted $HOME use and shebangs.
func userStateDirectory() (string, error) {
	if runtime.GOOS == "windows" {
		directory := os.Getenv("LOCALAPPDATA")
		if !filepath.IsAbs(directory) {
			return "", fmt.Errorf("%%LocalAppData%% is not an absolute path")
		}

		return directory, nil
	}

	// XDG requires ignoring relative paths.
	if directory := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(directory) {
		return directory, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".local", "state"), nil
}

// showsPrompt reports whether a question written to standard error can reach
// the contributor: a terminal, or a pipe such as "2>&1 | tee" that may end at
// one. A file or /dev/null would hide the question while the command waits.
func showsPrompt(errorOutput *os.File) bool {
	if term.IsTerminal(errorOutput.Fd()) {
		return true
	}

	info, err := errorOutput.Stat()

	return err == nil && info.Mode()&(os.ModeNamedPipe|os.ModeSocket) != 0
}

func outputTerminal(output *os.File) cli.Terminal {
	terminal := cli.Terminal{IsTerminal: term.IsTerminal(output.Fd()) && os.Getenv("TERM") != "dumb"}

	if !terminal.IsTerminal {
		return terminal
	}

	terminal.Width, _, _ = term.GetSize(output.Fd())
	terminal.Profile = colorprofile.Detect(output, os.Environ())

	// NO_COLOR uses presence of a nonempty value, including "0" and "false".
	if os.Getenv("NO_COLOR") != "" {
		terminal.Profile = colorprofile.ASCII
	}

	return terminal
}
