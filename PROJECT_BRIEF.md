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
arm64, Linux amd64 and Windows amd64. Windows implementation awaits native
runtime and client qualification. Linux runtime checks passed on Debian 12 under
amd64 emulation; the host record bounds the qualified clients and context.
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

Linux amd64 implements the same contributor journey and shared manifest as
macOS arm64, without lock management or forced replacement of compatible local
state. The [qualification record](internal/provision/testdata/qualification/increment9/README.md)
records fresh apply, initialization, actual MCP connections through both clients,
verify, unchanged reuse and meaningful failures on Debian 12 under Rosetta amd64
emulation. This is runtime evidence for that context, not hardware-native amd64
or all Linux distributions. macOS arm64's runtime check also passed.

The focused Windows feasibility assessment is complete. WSL was unavailable and
remains unqualified. A future WSL check must run OpenLune, installed tools and the client inside Linux;
it would not establish native Windows or Windows-to-WSL interoperability.

## Native Windows — implementation and qualification

Windows amd64 acquisition, executable discovery and wrappers, environment, paths
and publication adaptations are implemented. The
[Windows record](internal/provision/testdata/qualification/windows/README.md)
separates cross-compilation and existing-host regression checks from native
runtime evidence. No native Windows environment was available for this work.

The milestone remains open until fresh apply, initialization, actual MCP launch
through both supported clients, verify, unchanged reuse and meaningful failure
cases are qualified on Windows. Replay fixtures are provided; compilation alone
does not establish support.

Further hosts, including macOS amd64 and Linux arm64, remain candidates chosen
from contributor need using the same outcome-based checks.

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
