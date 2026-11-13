# Manual CLI test project

This is a manual-only sandbox for trying the built OpenLune CLI. The project
contains a tiny Go shipping calculator, project instructions and a reviewer
agent. It uses the supported manifest subset and has no external Go dependencies.
It is separate from the offline fixtures used by automated tests.

## Prepare a fresh copy

Run this from the OpenLune repository root. It builds the current working tree
and copies the project outside this checkout, so generated instructions do not
affect OpenLune's own development setup.

```sh
manual_root="$(mktemp -d "${TMPDIR:-/tmp}/openlune-manual.XXXXXX")"
go build -o "$manual_root/openlune" ./cmd/openlune
cp -R testdata/manual/project "$manual_root/project"
cd "$manual_root/project"
go test ./...
```

Keep this shell open: the commands below use `manual_root`. Run the preparation
again from the OpenLune repository root for each client or a clean reset. Keep
the committed project free of generated files and local state.

## Try the CLI

Choose either `claude-code` or `copilot-cli` on the first plan:

```sh
"$manual_root/openlune" plan --client claude-code
"$manual_root/openlune" apply
"$manual_root/openlune" verify
"$manual_root/openlune" plan
"$manual_root/openlune" apply
```

The first plan shows project instructions and the reviewer agent to add, and saves
the client choice locally. Use `plan --details` for generated file diffs and native
mappings. Apply and verify also accept `--details`; `--plain` only changes styling.
Apply asks for confirmation; use `--yes` when running without an interactive
terminal. Verify should pass. The last plan should report no configuration
changes, and the repeat apply should report unchanged environment configuration.

To keep your shell in another directory, pass `--directory` or `-C` on each
command. For example, these commands target the same temporary copy:

```sh
"$manual_root/openlune" plan -C "$manual_root/project" --client claude-code
"$manual_root/openlune" apply -C "$manual_root/project"
"$manual_root/openlune" verify -C "$manual_root/project"
```

The default `openlune/manifest.yaml` resolves inside that project. Custom
`--manifest` paths also start there. The client and manifest choices are saved
in that project's `.openlune/`; the directory option itself is not saved.

Inspect the files in the sandbox:

| Client | Project instructions | Reviewer agent |
| --- | --- | --- |
| Claude Code | `CLAUDE.md` | `.claude/agents/reviewer.md` |
| Copilot CLI | `.github/copilot-instructions.md` | `.github/agents/reviewer.agent.md` |

Selection and ownership are in `.openlune/`. Apply for the other client in the
same copy to keep both configurations. Selecting a client changes the next command's
target; it does not remove earlier outputs. Local edits still block commands for
the client using those outputs.

## Try updates and drift detection

Append a line to `openlune/instructions.md`, then run plan, apply and verify
again. Plan should show an update to project instructions; add `--details` to see the
selected client’s file diff.

Next, edit that generated instruction file directly. Verify should report drift,
and apply should refuse to overwrite the local edit. Undo that edit exactly to
continue, or prepare a fresh sandbox. Deleting only `.openlune/` leaves unowned
outputs that OpenLune will refuse to adopt.

## Optionally try an AI client

After applying, start your installed AI client from the sandbox project directory
using its normal interactive workflow. OpenLune does not start it. The client
uses your own authentication and settings, and model calls may incur charges.

Ask it to identify the project instruction's smoke marker without supplying the
marker in your prompt. Then select the `reviewer` agent using the client's agent
interface and ask:

> Review ShippingCents and its tests against the README. Explain the free-shipping
> boundary and report any correctness issues. Do not change files.

The instruction marker is `moonpost-manual-check`. The reviewer should be
discoverable, read and search project files, and explain that a subtotal of
5,000 cents qualifies for free shipping. The manifest leaves model and effort
inherited; this project does not qualify explicit settings or empty tool lists.

CLI checks only establish generated-file consistency. Actual client discovery
and effective tools remain unqualified until observed. If recording a client
check, include the client version, OS/architecture, launch command and execution
context, observed instruction/agent discovery, effective tools and any limits.
Do not infer tool restrictions from the model's description alone.

This sandbox focuses on instructions and agents. For MCP declarations and CLI
installation, see the [project MCP example](../../examples/README.md#mcp-runtime-probe) and
[3c qualification evidence](../../internal/cli/testdata/qualification/README.md).
Initialization has a separate [qualification walkthrough](../../internal/initialization/testdata/qualification/README.md).
The separate [skills example](../../examples/skills/README.md) covers local skill
publication and verification. This sandbox stays focused on instructions and agents.
