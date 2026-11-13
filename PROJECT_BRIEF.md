# OpenLune product brief

OpenLune is a FOSS CLI for declaring, reviewing, and reproducing a repository's AI
development setup. Maintainers share instructions, agents, skills, and MCP server
definitions; contributors choose their AI client. OpenLune generates native
configuration, provisions declared MCP packages and runtimes, and runs repository
initialization.

This brief records product direction, scope and priorities.
[ARCHITECTURE.md](ARCHITECTURE.md) explains manifest behavior, technical boundaries
and implementation constraints. [AGENTS.md](AGENTS.md) gives contributor working
instructions. Record each decision in the document responsible for it.

## Product principles

- **Shared intent, native meaning.** Maintain portable configuration once, preserve
  explicit requirements, and allow client-specific enhancements. Reject unsupported
  requests instead of silently weakening them or granting broader tools.
- **Contributor choice.** Select an AI client locally rather than imposing one in
  the shared manifest. Each plan/apply targets one client. Several clients may
  have managed outputs in one checkout.
- **Visible variation.** Show how requirements map to client tools, which settings
  are inherited, what will run, and where compatibility is limited. Reproduce
  declared configuration and locked dependencies. Do not promise identical AI
  output or the same permission enforcement across clients.
- **Evidence without unnecessary restrictions.** Allow faithfully represented,
  documented client settings without requiring runtime qualification of every
  combination. Disclose missing evidence. Reject requests when input is invalid,
  support is unimplemented, a dependency cannot honor them, or a concrete
  OpenLune boundary would be violated. Do not turn uncertainty into a product limit.
- **Dependencies included.** Automatic MCP package/runtime installation is a core
  feature. Delegate package management to mise and keep contributor environments isolated.
- **Proportionate safeguards.** Protect unmanaged configuration and local edits.
  Preview changes and publish each file atomically. Returned publication errors
  undo completed configuration and shared-lock writes when they remain unchanged.
  Failed cleanup or abrupt termination may need manual repair. General transaction
  and crash recovery systems are outside current scope.

## Intended experience

Keep shared inputs in `openlune/manifest.yaml`, with referenced Markdown and skill
directories beside it. Preview with `openlune plan --client <client>`, then run
`openlune apply`. Plan and apply remember the selected client and manifest path
as one local pair for the checkout. Later commands reuse those choices unless
overridden with `--client` or `--manifest`; verify reads them without saving
changes. Selection and ownership state live in local `.openlune/`; shared
dependency resolution lives beside the manifest in `openlune.lock`.

The manifest declares project instructions, named agents with shared Markdown
prompts and client-specific settings, skills, and MCP servers with optional
installation and initialization. Server tool exposure and agent tool access are
separate. See the [README](README.md#example) for the intended product example and
[offline example](examples/offline/README.md) for the currently runnable subset.

The [manual test project](testdata/manual/README.md) provides a small sandbox for
trying the built CLI and optionally checking actual client discovery. It uses
the current supported manifest subset and is not part of automated tests.

Use OpenLune / `openlune` consistently in naming. The selected self-contained SVG
artwork is in `assets/`: keep the README wordmark's geometry, gradient, and viewBox
synchronized with the master, changing only intrinsic dimensions. Use the same
artwork on light and dark surfaces.

CLI output uses a compact OpenLune heading, grouped review details, colored diffs
and a change summary. Keep complete review information visible, including inherited
settings, native grants, dependency locks, retained resources and compatibility
limits. Color supplements labels rather than carrying meaning alone.

Apply shows delayed spinners while resolving recipes and installing environments.
For multiple operations, progress bars count completed recipes or distinct
environments; they do not estimate download bytes or elapsed time. Completed and
failed operations leave permanent status lines. Redirected output stays plain and
unanimated. Configuration commands accept `--color auto|always|never` and `--plain`;
automatic color respects nonempty `NO_COLOR`. MCP launch output remains reserved
for the server protocol. Richer selection forms and interactive review are deferred.

## Website and user documentation — planned

Publish a custom product homepage at `openlune.io/` and user documentation at
`openlune.io/docs/`. Keep their source in this repository so implementation and
documentation can change together. The README remains a short introduction and
entry point. The brief and architecture remain contributor-facing contracts.

Start with getting started, task guides, CLI and manifest references, client
compatibility, and troubleshooting. Describe shipped behavior separately from
planned features and distinguish rendered configuration from actual runtime
qualification. Initially maintain one documentation set with an explicit release
or development label. Multiple versioned sets and interactive tools are deferred.

This work is not implemented. The [website implementation plan](WEBSITE_PLAN.md)
records the sequence and completion checks. The architecture records the planned
build approach; hosting prerequisites remain to be checked before publication.

## Current status and next slices

Status as of 2026-11-12. Rendering a client's files does not prove that the client
will discover or execute them as intended.

| Slice | Status / completion gate |
| --- | --- |
| 1. Manifest and fixtures | Implemented: strict instructions/agents subset, source loading, local selection, offline examples and version-attributed native references. |
| 2. Configuration workflow | Implemented: Copilot CLI and Claude Code rendering, plan/apply/verify, ownership and per-file atomic writes. Actual client discovery and effective tools/settings remain runtime-unqualified. |
| 3a. Managed mise acquisition | Implemented for mise 2026.11.6 on macOS arm64; explicit apply can acquire it. Initial npm/CodeGraph checks are recorded in the [qualification evidence](internal/mise/testdata/qualification/README.md). |
| 3b. Locked installation and launch | Implemented and connected to the MCP workflow. Callers declare tools and launch settings; mise manages runtimes and packages. Portable locks and local records cover every discovered installation. Tests on macOS arm64 cover fresh installation and unchanged reuse for Node/Python/CodeGraph together and for native jq. Missing installation roots or the saved executable fail before launch without downloading. Installed file contents are not audited. [Qualification evidence](internal/provision/testdata/qualification/README.md). |
| 3c. Native MCP workflow | Implemented: stdio declarations, independent shared locks, reviewed installation, saved launch and JSON entry ownership. Copilot CLI 1.0.83 on macOS arm64 passed native launch, explicit exposure and unchanged repeat apply using a local model stub. Claude rendering has offline coverage only. [Qualification evidence](internal/cli/testdata/qualification/README.md). |
| 4. Initialization | Implemented: [4a–4c](#increment-4-milestones) contracts, attempts, reviewed execution and apply integration. A real external Git initializer on macOS arm64 passed fresh execution, unchanged zero-write apply, second-client reuse and failure with explicit retry. Managed lookup has offline coverage. [Qualification evidence](internal/initialization/testdata/qualification/README.md). |
| Follow-up between 4 and 5 | Implemented: Copilot agent model/effort, empty Copilot tool lists, other-client instruction disclosures, literal prompts, process environment names and client-specific native names have offline coverage. Agent filenames use resource IDs. Client runtime behavior remains unqualified. See the [restriction review](ARCHITECTURE.md#restriction-review--current). |
| 5. Broader support | Planned: skills, capabilities, backends and hosts, each with focused tests and honest runtime evidence. |

Increment 3 passed fresh apply → actual client launch → unchanged repeat apply
for the recorded Copilot/Python smoke case. This does not qualify every package,
client or execution context. Skills may proceed separately once their small
metadata contract is agreed. Prioritize real client smoke checks. Broader work
does not need to wait for tests of every platform and client combination.

The loader accepts stdio MCP servers with optional ordered mise tool requirements
and direct initialization commands. Plan and verify stay offline. Explicit apply
may execute package/backend code and reviewed initialization. The client launches
servers through saved local OpenLune state without initializing. Skills, automations,
scoped instructions, agent MCP access and native-tool additions remain unimplemented
and are rejected by the loader.

Multiple clients can coexist in one checkout. OpenLune owns each generated file
or JSON entry once and records which clients use it. Client-specific outputs stay
independent. Shared outputs require agreement across the participating clients'
current manifests before publication. Conflicting formats or settings fail rather
than overwrite another client's configuration. Local selection changes which
client the next command targets; it does not remove previous outputs.

Client coexistence and shared-output updates have offline workflow coverage.
Actual simultaneous client discovery and runtime behavior remain unqualified.
The current Copilot and Claude MCP entry formats conflict at the same native
server name; distinct names in separate manifests can coexist. Removed client
claims remain protected. Explicit client removal and claim release are deferred.

Installation storage is local to each checkout. Commit the combined dependency
lock beside the manifest. JSON entry ownership preserves unrelated client settings
and keeps removed resources. Copilot supports explicit server exposure; Claude
rejects it rather than broadening the request. These are distinct from agent
permissions. See the architecture for the settled schema and workflow contracts.

Successful external initialization is reused from declared server environment
overrides, initializer settings and the selected executable, so a new terminal session alone does not
force another run. Execution still inherits the contributor's full environment,
with literal manifest overrides. Contributors request explicit rerun when changes
to inherited settings, repository contents or executable contents matter to the
initializer's effects. Apply detects effective environment changes during review.
This is local reuse of declared configuration, not a claim that inherited state
is reproducible.

External servers and initializers look up command names using the same effective
PATH. Server settings overlay the inherited environment; initializer settings
overlay those server settings. An initializer-specific PATH may intentionally
select a different executable. Absolute commands bypass lookup. Launch uses the
reviewed saved absolute server path without looking it up again.

Older successful attempts can be reused and upgraded without repeating effects
when their original complete inputs still match. An older digest alone cannot
prove reuse after inherited values change; that case requires explicit rerun.
Failed or interrupted attempts continue to require explicit retry.

## Increment 4 milestones

Treat increment 4 as one milestone with three ordered subtasks. Each subtask
should produce a reviewable commit. All three subtasks are implemented. Technical
contracts belong in [Initialization](ARCHITECTURE.md#initialization--current).

| Subtask | Scope | Completion gate |
| --- | --- | --- |
| 4a. Initialization contract and attempts | Implemented: literal command/args/env contract, versioned per-server attempts and input matching independent of client selection. Explicit per-server retry/rerun decisions have CLI support. | Architecture records schema, environment, attempt and CLI contracts. Offline tests distinguish fresh work, unchanged success, changed inputs and failed/interrupted attempts, and validate retry/rerun decisions. Matching and encoding run no commands and write no files. |
| 4b. Execution and failure handling | Implemented: execute a supplied reviewed command in its selected environment from the repository root. Save attempts atomically and require explicit retries after failure or interruption. | Fixture execution tests cover literal arguments, complete environment, EOF input, output streams, failure, cancellation, reuse and attempt-publication failure. Errors identify completed execution, possible remaining effects and manual cleanup. The workflow integration and qualification are recorded in 4c. |
| 4c. Apply integration and qualification | Implemented: manifest loading, offline plan/verify, managed command preparation, concrete review, explicit retry/rerun flags and initialization before configuration publication. Successful attempts are shared across clients. | End-to-end tests cover fresh initialization, unchanged reuse, changed inputs with explicit rerun, failure with explicit retry, cancellation, second-client reuse, multiple servers and changes during execution. A real external Git initializer passed the recorded completion gate. |

Increment 4 passed its completion gate with a real external Git initializer:
fresh execution, unchanged apply and second-client reuse, failure preventing new
configuration publication, and successful explicit retry. The
[qualification record](internal/initialization/testdata/qualification/README.md)
includes commands, environment, results and limits. No AI model call was made.

Keep initialization focused on execution and local attempts. Automatic repair or
rollback of package and initializer effects, and general process supervision,
remain deferred. Package installation and initializer effects can remain after a
failed apply.

Apply reuses successful unchanged initialization independently of client
selection. Changed inputs after success need an explicit per-server
rerun; failed or interrupted attempts need an explicit retry, possibly after
manual cleanup. Ordinary apply approval does not replace these choices. An
explicit rerun may repeat unchanged inputs after repository changes. A real managed
package initializer remains unqualified; the recorded smoke check uses external Git.

## Open design questions

Settle each contract when its feature is implemented; examples are not schema commitments.

- Provisioning: backend options, explicit lock refresh and more tested
  combinations. Exhaustive installed-file drift detection is deferred. Current
  checks cover saved launch metadata and paths; tools may change their installed
  files without triggering an audit.
- Portability: skill metadata, scoped instructions, agent MCP-tool references,
  native-tool additions, and additional capability families.
- Client lifecycle: explicit client removal or release of retained claims,
  runtime qualification of overlapping discovery, and explicit adoption/import.
- Later features: HTTP MCP and credentials, automations, additional distribution
  channels, and offline artifact-loading UX.

Saved executable plans, crash recovery, process supervision, and generic
rollback are deferred. Do not infer automation semantics or other unimplemented
behavior from the product feature list.
