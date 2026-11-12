# OpenLune product brief

OpenLune is a FOSS CLI for declaring, reviewing, and reproducing a repository's AI
development setup. Maintainers share instructions, agents, skills, and MCP server
definitions; contributors choose their AI client. OpenLune generates native
configuration and is intended to provision MCP packages, runtimes, and repository
initialization too.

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
- **Dependencies included.** Automatic MCP package/runtime installation is a core
  feature. Delegate package management to mise and keep contributor environments isolated.
- **Proportionate safeguards.** Protect unmanaged configuration and local edits.
  Preview changes and publish each file atomically. A partially completed apply may
  need manual repair. General transaction and recovery systems are outside current scope.

## Intended experience

Keep shared inputs in `openlune/manifest.yaml`, with referenced Markdown and skill
directories beside it. Preview with `openlune plan --client <client>`, then run
`openlune apply`. The contributor's choice and ownership state live in local
`.openlune/`; shared dependency resolution lives in
`openlune/openlune.lock`.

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
| 4. Initialization | In progress: [4a–4b](#increment-4-milestones) contracts, attempt matching and internal execution implemented. Apply integration (4c) remains planned. The loader still rejects initialization. |
| 5. Broader support | Planned: skills, capabilities, backends and hosts, each with focused tests and honest runtime evidence. |

Increment 3 passed fresh apply → actual client launch → unchanged repeat apply
for the recorded Copilot/Python smoke case. This does not qualify every package,
client or execution context. Skills may proceed separately once their small
metadata contract is agreed. Prioritize real client smoke checks. Broader work
does not need to wait for tests of every platform and client combination.

The current loader accepts stdio MCP servers with optional ordered mise tool
requirements. Plan and verify stay offline. Explicit apply may execute package or
backend code. The client launches servers through saved local OpenLune state.
Initialization has an internal executor but no manifest or apply support yet.
Skills, initialization declarations, automations, scoped instructions, agent MCP
access and native-tool additions are rejected by the loader.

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

## Increment 4 milestones

Treat increment 4 as one milestone with three ordered subtasks. Each subtask
should produce a reviewable commit. Subtasks 4a and 4b are implemented; 4c remains
planned. Technical contracts belong in
[Initialization](ARCHITECTURE.md#initialization--execution-current-apply-planned).

| Subtask | Scope | Completion gate |
| --- | --- | --- |
| 4a. Initialization contract and attempts | Implemented: literal command/args/env contract, versioned per-server attempts and input matching independent of client selection. Explicit per-server retry/rerun decisions are settled; CLI flags are deferred to 4c. | Architecture records schema, environment, attempt and CLI contracts. Offline tests distinguish fresh work, unchanged success, changed inputs and failed/interrupted attempts, and validate retry/rerun decisions. Matching and encoding run no commands and write no files. |
| 4b. Execution and failure handling | Implemented internally: execute a supplied reviewed command in its selected environment from the repository root. Save attempts atomically and require explicit retries after failure or interruption. | Fixture execution tests cover literal arguments, complete environment, EOF input, output streams, failure, cancellation, reuse and attempt-publication failure. Errors identify completed execution, possible remaining effects and manual cleanup. No manifest or apply integration, managed initializer lookup or real initializer qualification yet. |
| 4c. Apply integration and qualification | Connect initialization after installation and before configuration publication. Review its effects before execution and reuse successful attempts across clients. | End-to-end tests cover fresh initialization, unchanged reuse, changed inputs with explicit rerun, failure with explicit retry, cancellation and applying a second client. Record a real initializer smoke check. |

Increment 4 is complete when a real initializer succeeds once, an unchanged apply
and a second client reuse that success, and failure prevents new configuration
from being published. The failure/retry path must also pass. Record the commands,
environment and observed results; no AI model call is needed for this gate.

Keep initialization focused on execution and local attempts. Automatic repair,
rollback and general process supervision remain deferred. Package installation
and initializer effects can remain after a failed apply.

The internal executor reuses successful unchanged initialization independently
of client selection. Changed inputs after success need an explicit per-server
rerun; failed or interrupted attempts need an explicit retry, possibly after
manual cleanup. Ordinary apply approval does not replace these choices. An
explicit rerun may repeat unchanged inputs after repository changes. Connecting
these behaviors to apply and qualifying a real initializer remain planned in 4c.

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

Saved executable plans, automatic recovery, process supervision, and generic
rollback are deferred. Do not infer automation semantics or other unimplemented
behavior from the product feature list.
