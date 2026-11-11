// Package cli handles arguments, contributor selection, review, and exit status.
package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/selection"
	"github.com/dominikbraun/openlune/internal/state"
	"github.com/dominikbraun/openlune/internal/verification"
)

type Application interface {
	Plan(context.Context, planning.Request) (planning.Result, error)
	Apply(context.Context, application.Request) (application.Result, error)
	Verify(context.Context, verification.Request) (verification.Result, error)
}

// Options supplies caller-owned streams and whether prompts are permitted.
// Output and ErrorOutput are required. A nil Input behaves as EOF.
type Options struct {
	Input       io.Reader
	Output      io.Writer
	ErrorOutput io.Writer
	Interactive bool
}

func Run(ctx context.Context, args []string, repositoryRoot string, app Application, options Options) int {
	stdout, stderr := options.Output, options.ErrorOutput

	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(stdout, "Usage: openlune <plan|apply|verify> [--manifest path] [--client integration]")
		fmt.Fprintln(stdout, "apply [--yes]; each apply reviews the current configuration")
		fmt.Fprintln(stdout, "Offline configuration rendering; client runtime qualification and provisioning remain incomplete.")

		return 0
	}

	command := args[0]

	if command != "plan" && command != "apply" && command != "verify" {
		fmt.Fprintf(stderr, "openlune: unknown command %q; run openlune --help\n", command)

		return 2
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	manifestPath := flags.String("manifest", "", "repository-relative manifest (default: "+manifest.DefaultPath+")")
	clientID := flags.String("client", "", "client integration (no automatic default)")
	var yes bool

	if command == "apply" {
		flags.BoolVar(&yes, "yes", false, "approve the reviewed operations without an interactive prompt")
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

	fail := func(err error) int {
		fmt.Fprintf(stderr, "openlune %s: %s\n", command, terminalText(err.Error()))

		return 1
	}

	reader := bufio.NewReader(strings.NewReader(""))

	if options.Input != nil {
		reader = bufio.NewReader(options.Input)
	}

	chosen := client.ID(*clientID)
	store := state.FileSelectionStore{}

	if command == "verify" {
		if chosen == "" {
			var err error
			chosen, err = store.LoadClient(ctx, repositoryRoot)
			if err != nil {
				return fail(err)
			}
		}

		if !chosen.Valid() {
			return fail(fmt.Errorf("verify requires --client copilot-cli or --client claude-code, or an existing saved choice"))
		}
	} else {
		resolver := selection.Resolver{Store: store}

		if options.Interactive {
			resolver.Prompt = func(ctx context.Context, choices []client.ID) (client.ID, error) {
				fmt.Fprintf(stdout, "Choose client (%s): ", strings.Join([]string{string(choices[0]), string(choices[1])}, ", "))
				answer, err := reader.ReadString('\n')
				if err != nil {
					return "", fmt.Errorf("read client selection: %w", err)
				}

				return client.ID(strings.TrimSpace(answer)), ctx.Err()
			}
		}

		var err error
		chosen, err = resolver.Resolve(ctx, selection.Request{
			RepositoryRoot: repositoryRoot,
			ExplicitClient: chosen,
		})
		if err != nil {
			return fail(err)
		}
	}

	switch command {
	case "plan":
		result, err := app.Plan(ctx, planning.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   *manifestPath,
			Client:         chosen,
		})
		if err != nil {
			return fail(err)
		}

		printPlan(stdout, result)

	case "apply":
		result, err := app.Apply(ctx, application.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   *manifestPath,
			Client:         chosen,
			Confirm: func(ctx context.Context, result planning.Result) (bool, error) {
				printPlan(stdout, result)

				if yes {
					return true, ctx.Err()
				}

				if !options.Interactive {
					return false, fmt.Errorf("noninteractive apply requires --yes")
				}

				fmt.Fprint(stdout, "Proceed? [y/N] ")
				answer, err := reader.ReadString('\n')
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

		fmt.Fprintf(stdout, "Applied %d configuration change(s).\n", result.Changed)
	case "verify":
		result, err := app.Verify(ctx, verification.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   *manifestPath,
			Client:         chosen,
		})
		if err != nil {
			return fail(err)
		}

		for _, finding := range result.Findings {
			fmt.Fprintf(stdout, "%s: %s\n", terminalText(finding.Path), terminalText(finding.Message))
		}

		if len(result.Findings) != 0 {
			return 1
		}

		fmt.Fprintln(stdout, "Managed configuration matches declared inputs. Client runtime behavior is not verified.")
	}

	return 0
}

func printPlan(output io.Writer, result planning.Result) {
	fmt.Fprintf(output, "Client: %s; adapter: %s\n", result.Client, result.Compilation.Identity.AdapterVersion)

	for _, disclosure := range result.Compilation.Disclosures {
		fmt.Fprintf(output, "Note: %s\n", terminalText(disclosure))
	}

	ids := make([]string, 0, len(result.Compilation.Agents))

	for id := range result.Compilation.Agents {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	for _, id := range ids {
		agentCompilation := result.Compilation.Agents[id]
		tools := make([]string, 0, len(agentCompilation.Capabilities.Granted))

		for _, tool := range agentCompilation.Capabilities.Granted {
			tools = append(tools, fmt.Sprintf("%s=%v", tool.Name, tool.Capabilities))
		}

		fmt.Fprintf(output, "Agent %s: requested=%v; native tools=%s; inherited tools=%t; model=%s; effort=%s\n", id, agentCompilation.Capabilities.Requested, strings.Join(tools, ", "), agentCompilation.Capabilities.Inherited, settingText(agentCompilation.Model), settingText(agentCompilation.Effort))

		for _, disclosure := range agentCompilation.Capabilities.Disclosures {
			fmt.Fprintf(output, "  %s\n", terminalText(disclosure))
		}
	}

	for _, change := range result.Changes {
		fmt.Fprintf(output, "%s %s\n", change.Action, terminalText(change.File.Path))
		printDiff(output, change)
	}

	for _, name := range result.Retained {
		fmt.Fprintf(output, "retain %s (resource removed; ownership preserved)\n", terminalText(name))
	}

	if len(result.Changes) == 0 {
		fmt.Fprintln(output, "No configuration changes.")
	}
}

func settingText(setting adapter.Setting) string {
	if setting.Inherited {
		return "inherited"
	}

	return strconv.Quote(setting.Value)
}

// A single diff hunk shows all changed lines. Common prefix/suffix lines are
// omitted; this is intentionally simpler than a minimum-edit diff algorithm.
func printDiff(output io.Writer, change planning.Change) {
	before := strings.SplitAfter(string(change.Before.Content), "\n")
	after := strings.SplitAfter(string(change.After.Content), "\n")
	prefix := 0

	for prefix < len(before) && prefix < len(after) && before[prefix] == after[prefix] {
		prefix++
	}

	beforeEnd, afterEnd := len(before), len(after)

	for beforeEnd > prefix && afterEnd > prefix && before[beforeEnd-1] == after[afterEnd-1] {
		beforeEnd--
		afterEnd--
	}

	fmt.Fprintf(output, "--- %s (before)\n+++ %s (after)\n", terminalText(change.File.Path), terminalText(change.File.Path))

	for _, group := range []struct {
		marker string
		lines  []string
	}{
		{
			marker: "-",
			lines:  before[prefix:beforeEnd],
		},
		{
			marker: "+",
			lines:  after[prefix:afterEnd],
		},
	} {
		for _, line := range group.lines {
			if line == "" {
				continue
			}

			fmt.Fprintf(output, "%s%s\n", group.marker, terminalText(strings.TrimSuffix(line, "\n")))

			if !strings.HasSuffix(line, "\n") {
				fmt.Fprintln(output, "\\ No newline at end of file")
			}
		}
	}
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
