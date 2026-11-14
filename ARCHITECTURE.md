# OpenLune architecture

This guide records boundaries and behavior that matter across packages.
[PROJECT_BRIEF.md](PROJECT_BRIEF.md) owns product intent and priorities.
Unless marked planned, behavior below is implemented. Code and focused evidence
own format details and tested combinations; neither makes every existing
restriction a requirement to preserve.

## Boundaries and dependencies

| Responsibility | Owner |
| --- | --- |
| Commands, selection, presentation and confirmation | [CLI](internal/cli), wired by [cmd/openlune](cmd/openlune) |
| Decode declarations and load contained sources | [manifest](internal/manifest); [spec](internal/spec) holds resolved data |
| Native formats, discovery paths and capability mappings | [adapters](internal/adapter); rendering executes nothing and writes no files |
| Compare desired state, protect ownership, publish and verify | [planning](internal/planning), [application](internal/application), [state](internal/state), [verification](internal/verification) |
| Package management through supported mise interfaces | [mise](internal/mise) |
| Installation reuse, checked direct launch and server bindings | [provision](internal/provision), [mcp](internal/mcp) |
| Initializer execution and reuse of successful attempts | [initialization](internal/initialization) |

Mise owns tool syntax, backend selection, versions, dependencies and installation.
AI clients own native discovery, tool availability and permission enforcement.
OpenLune coordinates these dependencies without reproducing their resolution
rules or guessing narrower policies. Keep installation, launch, initialization
and publication separate where their inputs and effects differ.

## Validation and compatibility policy

Validate enough to honor declarations, protect contributor files and select the
intended executable. For each rejection, identify invalid input, a documented
dependency limitation, an implementation gap or a necessary execution/write
boundary. Missing runtime evidence normally calls for disclosure, not rejection.
An implementation gap is a current limit, not a permanent product rule.

Checks belong to the operation that needs them. Missing installation-preparation
files do not imply a broken saved launch. A new record layout or mise pin does
not by itself make installed packages incompatible. Compare meaningful behavior
before invalidating state; do not use a broad completeness check for convenience.

Accept dependency-supported choices beyond tested examples. Check the applicable
native interface before imposing restrictions: a CLI argument rule need not apply
to a configuration file. Preserve explicit settings or report why they cannot be
honored. Unrelated discoverable configuration is not automatically a write conflict.

## Manifest and sources

The default manifest is `openlune/manifest.yaml`, format `"0.1"`.
Explicit CLI choices override saved client/manifest choices. Plan and apply can
save that pair; verify neither prompts nor saves. No installed client is chosen
silently. `-C`/`--directory` selects the project root for that invocation.

The [loader](internal/manifest/manifest.go) defines the accepted schema. Unknown
or unimplemented fields fail rather than being silently ignored. Field names use
lower camel case. Resource IDs are stable ownership keys; native display names
are separate. Changing a display name does not rename the owned file.

Sources resolve beneath the manifest directory. Contained relative source links
are supported; reads must not escape that boundary. Project instructions and
agent prompts retain their bytes, including frontmatter-shaped text. OpenLune
does not evaluate templates, includes, URLs or shell substitutions in source text.

### Agents and tool choices

Agents have a description, prompt source and optional capabilities.
Omission inherits client defaults; `[]` requests no portable tools.
A client-specific capability list replaces the shared list. Model and effort
belong to the selected client's settings and retain native meaning.

Portable capabilities are `files.read`, `files.find`, `files.search` and
`files.write`. Mappings must not grant unrequested capabilities. Copilot's
combined search tool needs both find and search requested; Claude maps them
separately. Editing tools can reveal content and may require prior reads; tool
selection is not an information-flow sandbox.

Client-specific `nativeTools` add explicit native requests to an explicit
capability selection, including `[]` for native-only use. Inherit-plus-additions
is currently unsupported because the native allowlists cannot represent it.
Preserve native selector syntax and let the client resolve aliases. MCP grants
and all-tool wildcards are currently unsupported in this declaration. Claude rejects a
final empty tool selection because its subagent may not launch.

Native rules and their sources are recorded in the
[adapter evidence](internal/adapter/testdata/compatibility/README.md).
Do not infer account availability or effective model/tool behavior from rendering.

### Skills

Each skill declares a local source directory. Its `SKILL.md` supplies native name,
description and optional descriptive license, compatibility and metadata.
Behavior-changing frontmatter is currently unsupported; do not silently strip it.
[Skill loading](internal/manifest/skill.go) and
[adapter fixtures](internal/adapter/testdata/skills/README.md) describe the subset.

Copy literal files, supporting assets and owner-execute intent. Links within a
skill must remain within that skill. Reject source/output overlap that would make
publication alter the next source snapshot. Publish separately owned files under
the resource ID; do not take ownership of the directory or execute skill scripts.
Client discovery can overlap or be overridden by other settings.

## Review and publication

Plan is offline and executes no package, initializer or client code. Apply
reviews declared work, rechecks inputs, prepares dependencies, initializes and
publishes configuration. Expected discovery of a declared managed command is
covered by the original approval. Material changes outside that approval stop
apply for a new review. `--yes` does not bypass conflicts or authorize retries.

Default output describes resources and meaningful changes, including changed
launch commands, literal arguments and declared overrides when tools are reused.
Retained resources and actionable errors remain visible. Internal hashes, full
diffs and routine qualification details belong behind `--details`. Detail,
color and plain-output flags never change authorization or execution. Escape
terminal controls without changing authored content; never dump inherited
environment values. MCP stdout is reserved for protocol traffic.

Protect unmanaged destinations and local edits. Shared files or JSON entries
require agreement among participating clients; private outputs stay independent.
JSON publication preserves unrelated values. A native entry and its saved launch
binding must agree, including initialization. Removed declarations currently
retain outputs and claims; do not treat absence as permission to delete or adopt.

The writer checks observed state and publishes complete files through the host's
link/rename operations, with ownership published last. Unix replacements are
atomic; Windows rename does not provide that guarantee. Returned publication
errors undo writes only while the published result remains unchanged. Preserve intervening edits and report any
incomplete cleanup. Skill updates track owner-execute intent where the filesystem
exposes it; Windows rollback checks the native read-only attribute. Other existing
permissions are preserved through host APIs. This is bounded rollback, not an
atomic transaction across all files or package/initializer effects.

Current operation assumes trusted local directories and one apply at a time.
Native output and state paths reject symlinks to avoid redirecting writes.
There is no general crash recovery, cross-process coordination or protection
against hostile filesystem replacement. Recovery must name the affected resource
and preserve ownership and attempt evidence; deleting bookkeeping is not a repair
strategy. These limits do not justify a generic transaction framework.

## Installation and launch

`mcp.<id>` declares a stdio command, literal arguments and environment overrides,
with optional ordered `install.tools: [{tool, version}]` requirements.
Tool identifiers and version text pass unchanged to normal `mise install`.
There is no dependency-lock step, resolver-bootstrap phase, backend allowlist or
OpenLune dependency graph. Fresh installations can resolve different transitive
versions; unchanged reuse does not upgrade packages.

Managed provisioning is implemented for macOS arm64, Linux amd64 and Windows
amd64. Windows native runtime and client qualification is pending in the
[Windows record](internal/provision/testdata/qualification/windows/README.md). Linux
acquires the static musl mise executable; installed tools retain their own host
requirements. The [host record](internal/provision/testdata/qualification/increment9/README.md)
bounds Linux runtime qualification to Debian 12 under Rosetta amd64 emulation.
Acquisition verifies its pinned mise binary; that pin is provenance, not the
compatibility policy for already installed packages. Storage is private to the
checkout, isolated from personal mise configuration and inherited contributor
variables.

Installation reuse follows tool requirements and host. Each server has its own
launch settings. Launch-only edits reuse compatible tools, and missing command
lookups can be prepared without reinstalling. Keep supported prior installations
at their existing paths; representation changes must not discard working state.
[Reuse](internal/provision/reuse.go) and [record readers](internal/provision/launch.go)
own compatibility details.

Use mise's reported roots, executable and environment through supported
`ls`, `where`, `which` and `env` interfaces. Preserve runtime variables and PATH
order. Managed execution stays within the checked private installation and system
paths; never fall back to an unrelated contributor PATH executable. The managed
`HOME`, `PATH` and `MISE_*` overrides are reserved to maintain that isolation.
Windows also protects its home/configuration aliases and system-root variables.
Saved launch rejects redirects of active private profile and default scratch
directories; absent preparation directories and explicit scratch overrides remain
independent of that check.
Environment keys follow host case semantics; conflicting aliases within one
declared layer fail, while initializer overrides still take precedence over
server overrides. Windows scratch-directory and executable-extension choices
remain configurable.
If a supported package layout cannot be represented, revisit the representation
rather than adding a backend-wide rejection.

Saved launch validates the intended executable and runtime boundaries without
querying or acquiring mise. It does not require disposable mise preparation files
or inventory package contents. Restore missing preparation files only when a
later mise operation needs them; preserve edits. Acquisition failures before
package execution are retryable with ordinary apply. Failures with possible
package effects retain those effects and provide specific inspection guidance.

Without `install`, command names use the effective inherited PATH; explicit
relative paths resolve against the project root, and absolute paths bypass lookup.
Windows lookup uses the effective `PATHEXT`. A drive-relative path on the project
drive uses that root; a different drive uses Windows' per-drive current directory.
Invalid explicit paths never fall back to another command. External commands may
use executable symlinks and are not confined to managed storage. Arguments and
environment values receive no implicit shell expansion. Windows batch wrappers
use the system command interpreter with argument encoding for ordinary forwarding
wrappers. The wrapper owns subsequent parsing. Unsupported batch path/argument
forms fail before execution; notably, UNC working directories require a mapped
drive because cmd.exe otherwise changes the execution directory. Direct binaries
continue to use Go's process APIs. Cancellation stops the direct child, without
descendant-process supervision.

Both adapters share an inherited-exposure entry in `.mcp.json`, invoking the
stable absolute OpenLune binary through `mcp run`. Copilot supports explicit
server exposure lists; Claude currently rejects them rather than broadening the
request. Server exposure does not grant agent MCP access.

`mcp run` uses saved absolute launch state from the repository root, without
reading the manifest, initializing, resolving or downloading. The client starts
each server; OpenLune is not a supervisor. Relocation of a checkout or executable
currently requires inspection and reapply.

## Initialization

An optional `initialize: {command, args, env}` runs directly from the project
root after installation and before configuration publication. It receives EOF
input. Its executable is selected independently of the server's launch command.
Managed execution uses the checked tool environment; external execution inherits
the apply environment. Server overrides apply first, then initializer overrides.

Reuse successful initialization across clients when its meaningful inputs match.
Shadowed server values, server launch arguments and acquisition-version changes
do not repeat it. Recheck the effective execution context during apply, but do
not persist incidental inherited external environment values as reuse identity.
Repository contents and executable contents are not tracked; contributors can
request rerun when changes to those or inherited settings matter.

| Previous attempt | Action |
| --- | --- |
| None | Run within approved apply. |
| Matching success | Reuse without execution or routine writes. |
| Success with meaningful changes, or deliberate repetition | Require `--rerun-init <id>`. |
| Failure or interruption | Require `--retry-init <id>`; effects may remain. |

Record an attempt before execution so interrupted work cannot silently become a
fresh run. An ordinary approval or `--yes` supplies neither retry nor rerun.
Successful effects remain if later work fails. Compatible older attempts upgrade
without execution when equivalence can be established; an opaque digest alone
cannot establish missing historical inputs. Report that specific limit rather
than assuming success or deleting the attempt.
[Matching](internal/initialization/contract.go) and
[attempt readers](internal/initialization/attempt.go) own the encodings.

## Website

Planned, not implemented: one static Astro project in `docs/`, with a custom
homepage at `/` and Starlight documentation at `/docs/`. Use Markdown by default,
supported Starlight routing and minimal branding changes. Website dependencies
stay separate from the Go CLI. Reuse the master artwork in `assets/`.

GitHub Pages through Actions is proposed, not configured. Confirm hosting and
domain control before deployment. Pull requests should validate without publishing;
publish only a checked build for the documented revision. Local site work does
not depend on DNS access. Validate the actual getting-started journey, links,
search and usable mobile/desktop navigation before claiming completion.

## Evidence

Read only the evidence relevant to the change. These records describe checks
performed, not additional product requirements or permanent input allowlists.

- [Host compatibility](internal/provision/testdata/qualification/increment9/README.md):
  Linux implementation and bounded Debian/Rosetta runtime checks, release integrity
  and Windows assessment.
- [Windows implementation](internal/provision/testdata/qualification/windows/README.md):
  acquisition evidence, execution limits, regression checks and native replay.
- [Workflow and provisioning](internal/provision/testdata/qualification/increment8/README.md):
  launch reuse, failures, compatibility transitions, Python/uv and npm checks.
- [Shared MCP configuration](internal/adapter/testdata/mcp-shared/README.md):
  client acceptance and fixture connection, with explicit runtime limits.
- [Agent rendering](internal/adapter/testdata/compatibility/README.md) and
  [skills](internal/adapter/testdata/skills/qualification/README.md):
  native references and bounded discovery evidence.
- [External initialization](internal/initialization/testdata/qualification/README.md)
  and [normal installation](internal/provision/testdata/qualification/7d-installation.md):
  focused replay procedures and historical results.

Ordinary tests use temporary repositories and fake homes without network or paid
model calls. Runtime claims need actual recorded execution with versions and
context. Passing offline verification does not establish client discovery,
effective permissions or model-visible behavior.
