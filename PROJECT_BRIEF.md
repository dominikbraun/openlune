# OpenLune product brief

OpenLune is a FOSS CLI for sharing a repository's AI development setup.
Maintainers declare instructions, agents, skills and MCP servers once.
Contributors choose an AI client, review the setup and apply it. OpenLune generates
native configuration, installs declared tools and runs initialization.

## Desired experience

A contributor should be able to get the project's MCP servers and AI guidance
working without learning package-resolution internals or repairing OpenLune's
bookkeeping. The manifest expresses intent; mise manages packages; the AI client
owns discovery, permissions and server lifecycle.

- **Preserve intent.** Keep literal content, version requests and explicit tool
  choices. Use native features faithfully; never silently broaden access or
  substitute a requirement.
- **Make ordinary work ordinary.** Reapplying an unchanged setup does no work.
  Changing a launch does not reinstall unchanged tools. Choosing another client
  does not repeat successful initialization or require duplicate declarations
  when the clients can represent the same intent.
- **Keep implementation costs internal.** Hashes, cache files, acquisition pins
  and record layouts are not contributor decisions. Preserve compatible working
  state when these change. Do not pursue dependency-graph reproduction or
  metadata completeness as product goals.
- **Make safeguards earn their cost.** A rejection, state record or extra review
  must protect a concrete outcome, such as preserving edits or preventing
  unintended execution. Existing checks need the same justification as new ones.
  Missing test evidence alone is not a reason to forbid a valid choice.
- **Review meaningful changes.** Show the environment, commands, declared
  overrides and effects. Ask again only when the approved work materially changes.
  Put internal details behind `--details`; keep actionable failures visible.

The normal journey is `plan → apply → verify`. Client and manifest choices stay
local to the checkout. Plan previews without running packages; apply prepares
and publishes the reviewed setup; verify checks local configuration and
prerequisites. Successful configuration does not prove actual client discovery
or model behavior.

## Current scope

Copilot CLI and Claude Code support project instructions, agents, local skills
and stdio MCP configuration. Agent settings include portable file capabilities
and client-specific native tools, model and effort. MCP installation and direct
initialization are implemented; managed provisioning is implemented for macOS
arm64 and Linux amd64. Linux runtime and client qualification remains pending.
Compatible inherited-exposure MCP declarations share one native entry.

OpenLune protects unmanaged configuration and local edits. Removed resources
currently remain retained and may still be discovered; removal and adoption
workflows are not implemented. Package and initializer effects can remain after
failure. These limits describe current support, not permanent product choices.

Increment 8's workflow corrections are implemented. The
[qualification record](internal/provision/testdata/qualification/increment8/README.md)
describes their coverage. Evidence qualifies only the recorded versions,
recipes, host and context; historical checks are not guarantees for current code.

## Increment 9 — Linux support and host compatibility

Linux implementation and the Windows feasibility assessment are complete. The
[qualification record](internal/provision/testdata/qualification/increment9/README.md)
records passing macOS checks and the Linux runtime/client checks still pending
because a test host was unavailable.

The goal is the same contributor journey on Linux amd64, without changing the
shared manifest or reintroducing lock management. Preserve macOS arm64 support.

- **9a — Host compatibility.** Identify assumptions in acquisition, executable
  discovery, environment, paths and process handling. Keep compatible local state
  usable and preserve macOS arm64 behavior. Add only the distinctions needed by
  the next host, not a general portability framework. Include a focused native
  Windows feasibility assessment: identify dependency and execution/path blockers
  and avoid adding unnecessary Unix assumptions. Windows implementation is not
  required to complete increment 9.
- **9b — Linux amd64.** Implement it and exercise fresh apply, initialization,
  actual client MCP launch, verify and unchanged reuse. Cover meaningful failure
  cases. Report implementation and runtime qualification separately if a test
  host or client is unavailable.
- **9c — Optional WSL qualification.** If a test environment is available, exercise
  the Linux workflow with OpenLune, installed tools and the AI client all running
  inside WSL. This does not establish native Windows support or Windows-to-WSL
  client interoperability and is not required to complete increment 9.

Cross-compilation or downloading mise alone does not establish host support.
Host work does not depend on qualifying every package or backend.

## Next host milestone — native Windows

Native Windows amd64 support is a separate planned milestone. Resolve Windows
executable discovery and wrappers, environment, paths, filesystem behavior and
process handling. Qualify fresh apply, initialization, actual MCP launch through
both supported clients, verify, unchanged reuse and meaningful failure cases on
Windows. Report implementation and runtime qualification separately.

The increment 9 assessment may support bringing this work forward if the changes
are small and a Windows test environment is available; it is not a completion
requirement for increment 9. Further hosts, including macOS amd64 and Linux
arm64, remain candidates chosen from contributor need using the same
outcome-based checks.

## Website and later work

Planned: a custom homepage at `openlune.io/` and user documentation at
`/docs/`, maintained in this repository. Explain getting started, common tasks,
CLI/manifest usage and troubleshooting for a clearly identified release or
development revision. Keep the README a useful entry point. Website construction
and deployment are not implemented; the [architecture](ARCHITECTURE.md#website)
records the agreed build direction and proposed hosting.

Later work includes client removal/adoption, explicit package upgrades,
additional clients and capability families, scoped instructions, agent MCP
access, HTTP MCP, credentials and automations. These are not schema commitments.
Do not add migration frameworks, process supervision, exhaustive package audits
or crash recovery without a concrete use case.

[README.md](README.md) owns user instructions;
[ARCHITECTURE.md](ARCHITECTURE.md) owns technical boundaries.
Completed task plans and decision history belong in Git history, not routine
agent context.
