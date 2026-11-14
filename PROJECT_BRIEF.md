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
- **Environment first.** Reduce the work of maintaining a useful development
  environment. Default interactions explain the instructions, agents and tools
  contributors will have, and the actions needed to prepare them. Generated files
  and OpenLune bookkeeping are implementation details available on request.
- **Provision the user's intent.** Contributors care about the runtime they need,
  any runtime version requirement, the package and its version, and the commands
  to initialize and run it. OpenLune should turn those declarations into a working
  environment with little setup burden. Preserve explicit version requests and
  command semantics, and let mise handle package management. Reproducing every
  transitive dependency or installation detail is not a product goal.
- **Complexity must earn its place.** Add checks, state and review steps when they
  protect a concrete user outcome: honoring declarations, avoiding unintended
  changes, reusing working installations or explaining failures. Technical
  completeness alone does not justify a restriction or extra contributor work.
  Judge provisioning changes by whether declared tools can be installed and run,
  not by how much internal state OpenLune can reproduce or audit.
  Internal representation changes must not create new contributor work by
  themselves. Preserve compatible installations and successful initialization,
  and ask for another decision only when the approved work materially changes.
  Existing safeguards and workflow stages need the same justification as new ones.
- **Visible variation.** Show how requirements map to client tools, which settings
  are inherited, what will run, and where compatibility is limited. Honor
  declared configuration, requested versions and commands. Do not promise identical AI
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
  undo completed configuration writes when they remain unchanged.
  Failed cleanup or abrupt termination may need manual repair. General transaction
  and crash recovery systems are outside current scope.

## Intended experience

Keep shared inputs in `openlune/manifest.yaml`, with referenced Markdown and skill
directories beside it. Preview with `openlune plan --client <client>`, then run
`openlune apply`. Plan and apply remember the selected client and manifest path
as one local pair for the checkout. Later commands reuse those choices unless
overridden with `--client` or `--manifest`; verify reads them without saving
changes. Selection, ownership and installation state live in local `.openlune/`. The
manifest is the shared declaration; OpenLune manages no shared dependency lock.

Run `openlune plan --directory <project> --client <client>` to target another
project from the current directory. Plan, apply and verify accept `--directory`
and its `-C` alias. The target keeps its own manifest choices, local state and
generated files. Select the directory on each invocation; it is not remembered.
`mcp run` also accepts these directory options to launch one applied server by
its required `--server` resource ID. Clients launch each configured stdio server
separately; OpenLune does not provide a combined multi-server proxy.

The manifest declares project instructions, named agents with shared Markdown
prompts and client-specific settings, skills, and MCP servers with optional
installation and initialization. Server tool exposure and agent tool access are
separate. See the [README](README.md#example) for the intended product example and
[project example](examples/README.md) for a combined instructions, agents
and managed MCP walkthrough. Its default manifest includes all three; focused
variants support configuration-only use.

The [manual test project](testdata/manual/README.md) provides a small sandbox for
trying the built CLI and optionally checking actual client discovery. It uses
the current supported manifest subset and is not part of automated tests.

Use OpenLune / `openlune` consistently in naming. The selected self-contained SVG
artwork is in `assets/`: keep the README wordmark's geometry, gradient, and viewBox
synchronized with the master, changing only intrinsic dimensions. Use the same
artwork on light and dark surfaces.

### Environment-centered CLI — current

The default CLI experience answers “what will my development environment look
like?” and “what needs to happen next?”. Use a compact OpenLune heading and a
readable tree of project instructions, named agents, skills and MCP servers for the
selected client. Show useful agent descriptions, configured model and effort,
tool access, and whether resources will be added, updated or left
unchanged. Keep server tool exposure distinct from agent access. Describe
installation and initialization as preparation of the environment.

`plan` previews the intended environment. `apply` reviews it and reports what
was configured or prepared. `verify` reports whether the declared environment's
managed configuration and prerequisites match local state. These commands do not
claim that an AI client discovered the resources or that a server is running.

Use `--details` for full technical review: generated file diffs, internal JSON,
native mappings, installation information, ownership changes and exhaustive
compatibility disclosures. Keep routine runtime caveats in details and explain
that option in help rather than repeating it in every result. Omit inherited
model and effort fields from the default view. Keep inherited versus explicit
tool selections visible, using separate labels for agent access and server
exposure without repeating their conceptual distinction for every server.
The default view keeps concise, relevant notices. Always surface actionable
failures, retained resources that may still affect the environment, and work
requiring approval.
Show commands that will run and explain material effects in ordinary language;
do not require the contributor to understand internal records to approve work.

The Terraform analogy describes shared declarations and repeatable setup, not
the desired interaction burden. Avoid repeated walls of metadata and warnings,
new approval steps and bookkeeping tasks without a concrete user need. Color
supplements labels rather than carrying meaning alone. Emphasize resource names,
keep secondary labels quiet, and use restrained status colors consistently across
commands. Plain and redirected output retain the same environment-centered
information.

This presentation is implemented. The
[CLI implementation plan](CLI_EXPERIENCE_PLAN.md) records its scope and validation.

Apply shows delayed spinners while installing environments.
For multiple operations, progress bars count completed distinct environments; they do not estimate download bytes or elapsed time. Completed and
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

Status as of 2026-11-14. Rendering a client's files does not prove that the client
will discover or execute them as intended.

| Slice | Status / completion gate |
| --- | --- |
| 1. Manifest and fixtures | Implemented: strict instructions/agents subset, source loading, local selection, offline examples and version-attributed native references. |
| 2. Configuration workflow | Implemented: Copilot CLI and Claude Code rendering, plan/apply/verify, ownership and per-file atomic writes. Actual client discovery and effective tools/settings remain runtime-unqualified. |
| 3a. Managed mise acquisition | Implemented for mise 2026.11.6 on macOS arm64; explicit apply can acquire it. Initial npm/CodeGraph checks are recorded in the [qualification evidence](internal/mise/testdata/qualification/README.md). |
| 3b. Installation and launch | Implemented and connected to the MCP workflow. Callers declare tools and launch settings; mise manages runtimes and packages. Local records cover every discovered installation; 7d replaces the original locked workflow. Tests on macOS arm64 cover fresh installation and unchanged reuse for Node/Python/CodeGraph together and for native jq. Missing installation roots or the saved executable fail before launch without downloading. Installed file contents are not audited. [Qualification evidence](internal/provision/testdata/qualification/README.md). |
| 3c. Native MCP workflow | Implemented: stdio declarations, reviewed installation, saved launch and JSON entry ownership. Copilot CLI 1.0.83 on macOS arm64 passed native launch, explicit exposure and unchanged repeat apply using a local model stub. Claude rendering has offline coverage only. [Qualification evidence](internal/cli/testdata/qualification/README.md). |
| 4. Initialization | Implemented: [4a–4c](#increment-4-milestones) contracts, attempts, reviewed execution and apply integration. A real external Git initializer on macOS arm64 passed fresh execution, unchanged zero-write apply, second-client reuse and failure with explicit retry. Managed lookup has offline coverage. [Qualification evidence](internal/initialization/testdata/qualification/README.md). |
| Follow-up between 4 and 5 | Implemented: Copilot agent model/effort, empty Copilot tool lists, other-client instruction disclosures, literal prompts, process environment names and client-specific native names have offline coverage. Agent filenames use resource IDs. Client runtime behavior remains unqualified. See the [restriction review](ARCHITECTURE.md#restriction-review--current). |
| 5. Repository skills | [5a–5c](#increment-5-repository-skills--implemented) implemented: local sources, native review, per-file publication, executable intent, ownership and verification. Copilot CLI 1.0.83 passed discovery and body loading in the recorded isolated smoke context. Claude has offline coverage only. [Evidence](internal/adapter/testdata/skills/qualification/README.md). |
| 6. Agent tool access | 6a implemented for file changes (`files.write`), with offline coverage. 6c implements client-native tool additions with offline coverage. See [6a and 6c](#increment-6-agent-tool-access--planned). |
| 7. Provisioning coverage | 7a and 7b qualified the original workflow. 7c is deferred because existing identifier syntax represents the needed option. 7d implements normal installation without dependency locking, with current Python/uv, npm and native-tool qualification. See [7a–7d](#increment-7-provisioning-coverage). |
| 8. Contributor workflow simplification | Planned from both product-experience audits: simplify setup and updates, preserve compatible installations, justify launch checks and initialization decisions, and improve client choice. See [8a–8i](#increment-8-contributor-workflow-simplification--planned). |
| 9. Additional hosts | Planned: platform and local installation contracts, then one additional host at a time. See [9a–9c](#increment-9-additional-hosts--planned). |

Increment 3 passed fresh apply → actual client launch → unchanged repeat apply
for the recorded Copilot/Python smoke case. This does not qualify every package,
client or execution context. Skills have their own contracts and qualification
record. Prioritize real client smoke checks. Broader work
does not need to wait for tests of every platform and client combination.

The loader accepts stdio MCP servers with optional ordered mise tool requirements
and direct initialization commands. Plan and verify stay offline. Explicit apply
may execute package/backend code and reviewed initialization. The client launches
servers through saved local OpenLune state without initializing. The loader also
accepts local skill directories under the [skill contract](ARCHITECTURE.md#repository-skills--current).
Both adapters support skill plan, apply and verify, including file ownership and
owner-execute intent. Applying or verifying never runs skill scripts. Automations, scoped
instructions and agent MCP access remain unimplemented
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

Installation storage is local to each checkout. Commit the manifest and sources;
keep installation state local. JSON entry ownership preserves unrelated client settings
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

The current matching also retains server overrides hidden by initializer values.
This is an implementation limitation addressed by 8h: only the effective declared
inputs should determine reuse. Recording declarations for review does not justify
repeating initialization when its inputs are unchanged.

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
selection. The current implementation requires an explicit per-server rerun after
any persisted input-digest change. Increment 8a/8f/8h narrows this to meaningful
initialization changes; internal identity and shadowed values must not trigger
another run. Failed or interrupted attempts need an explicit retry, possibly after
manual cleanup. Ordinary apply approval does not replace these choices. An
explicit rerun may repeat unchanged inputs after repository changes. Increment 7a
adds a [managed TypeScript initializer check](internal/initialization/testdata/qualification/managed/README.md)
alongside increment 4's external Git evidence.

## Broader support sequence

Milestones 5a–5c, 6a and 6c are implemented; 6b was removed from scope.
Increment 7 status and evidence are recorded below. Increment 8 prioritizes the
product-experience audit findings before additional-host work in increment 9.
Both remain planned. Each milestone should produce a reviewable change with its
own completion checks. Contract milestones settle the named decisions before
dependent code is implemented; this plan does not itself accept new manifest fields. The
[open technical contracts](ARCHITECTURE.md#broader-support-contracts--open)
identify the decisions to resolve for each area.

Increments 7–9 can proceed independently of skills and agent tools. Host work
does not require support for every mise backend. Within increment 6, native
additions can follow the existing capability resolver without waiting
for every proposed capability family. Scoped instructions, new AI clients, HTTP
MCP, credentials and automations are outside these increments. Website work keeps
its separate plan.

For each implemented milestone, update the current contracts, runnable examples
and status. Ordinary tests remain offline. Record runtime checks by client/tool
version, host and execution context, including failures and unavailable checks.
Documented rendering may ship with an explicit runtime-unqualified disclosure;
an unavailable smoke test does not justify rejecting otherwise faithful inputs.
Do not mark runtime qualification complete without a successful recorded run.

Prioritize closing the remaining evidence gaps alongside this work: Claude MCP
launch, instruction discovery, and agent discovery/settings. Increment 7a closes the
managed-initializer gap for its recorded TypeScript recipe. None of these checks
reopens increment 4's completed external-initializer gate or blocks unrelated work.

### Increment 5: Repository skills — implemented

Outcome: maintain a local skill directory once and publish it for the selected
client through plan → apply → verify. Target the existing Copilot CLI and Claude
Code adapters, reporting concrete differences instead of assuming identical
discovery or invocation behavior. Remote skill installation and skill dependency
management are outside this increment.

**5a. Source and metadata contract — implemented.** The manifest declares stable
skill IDs and local source directories. `SKILL.md` supplies required name and
description plus optional descriptive metadata. Native names and source-directory
names remain independent of resource IDs. The architecture records metadata,
containment, native discovery paths, client limits and publication decisions.

Completion: offline loader/spec tests cover skill-only and multiple-skill
manifests, malformed metadata, contained links and escaping/cyclic sources,
binary supporting assets, owner-execute intent and independent resolved copies.
Loading executes nothing and writes no files. Publication and bounded runtime
qualification are recorded in 5c.

**5b. Native rendering and review — implemented.** Both adapters render literal
skill files and supporting assets into resource-ID directories. Offline plan
review shows metadata, source/output mappings, executable intent, inherited
behavior and client differences. Compilation is deterministic, reads and writes
no files, and runs no processes. Publication and verification are implemented in 5c.

Completion: [version-attributed native fixtures](internal/adapter/testdata/skills/README.md)
cover both clients, literal content, supporting files and executable scripts.
Tests distinguish invalid declarations and file trees from adapter name/length
limits, invocation collisions and unsupported skill-directory plugins. Broad valid
names and long Claude descriptions remain accepted with relevant disclosures.
No skill is silently weakened or dropped. Rendering references alone do not
qualify runtime behavior.

**5c. Publication, ownership and discovery evidence — implemented.** Skill files
use the shared writer and multi-client ownership model. Review checks every file,
protects unmanaged and locally edited destinations, and retains removed outputs.
Retained skill files can remain discoverable or affect execution. Directories are
not owned as a unit; automatic cleanup and adoption remain unimplemented.

Completion: offline workflows cover fresh apply, verify, unchanged zero-write
apply, source edits and additions, removed files and skills, second-client use,
shared content and executable agreement, review-time changes and publication
failure. Owner-execute intent participates in drift, review, sharing and bounded
rollback. Applying and verifying never execute skill scripts. The
[runnable local example](examples/skills/README.md) and
[qualification procedures](internal/adapter/testdata/skills/qualification/README.md)
cover both clients. Copilot CLI 1.0.83 on macOS arm64 passed discovery and body
loading through its native skill tool against a local model stub, followed by
zero-write repeat apply/verify. Claude CLI was unavailable on PATH, so its discovery
and invocation remain unqualified. Supporting-script execution, automatic selection
and other names, versions or contexts remain unqualified.

### Increment 6: Agent tool access — planned

Outcome: express useful agent access beyond the original read/find/search subset
without conflating built-in capabilities, MCP server exposure and agent grants.
The exact declarations and composition rules must be settled in the architecture
before their implementation. Each milestone can ship separately.

**6a. Additional portable capability families — implemented for file changes.**
`files.write` selects creation and modification tools: Copilot's edit group and
Claude's Edit, Write and NotebookEdit. Review explains the native grants and
limits, including prior-read requirements and content revealed through editing.
Offline tests cover mapping, rendering, client replacement and workflow convergence.
Runtime behavior remains unqualified. Portable command execution and further families
remain deferred; no shell fallback is introduced.

Completion: focused resolver/adapter tests cover exact grants, combined native
tools, duplicates, omitted and empty requests, client replacement semantics and
requests that would grant more than requested. Review shows the resulting native
tools. Add evidence and limits for each implemented family; do not introduce a
generic shell fallback or claim a universal permission sandbox.

**6c. Client-native tool additions — implemented.** Declare
`agents.<id>.clients.<client>.nativeTools` alongside explicit capabilities.
Use `capabilities: []` for native-only access. Nonempty additions with inherited
capabilities fail because native allowlists cannot express that composition.
Empty additions add nothing. Review separates native requests from portable
mappings and shows the final list. Exact duplicates are removed; alias resolution
remains client-owned. Native tool availability remains
client-dependent and runtime-unqualified. MCP namespaces and all-tool wildcards
are outside this route.

Completion: tests cover selected-client isolation, composition, deduplication,
omitted/empty values and supported native identifiers. Review distinguishes
portable mappings from explicitly requested native access. Dependency-owned
syntax is not narrowed to a list of tested examples. Unsupported settings fail
with their concrete reason instead of silently disappearing.

### Increment 7: Provisioning coverage

Outcome: demonstrate more of the existing data-driven mise integration and close
specific integration gaps. Broad tool identifiers are already accepted; adding
qualification does not create a production backend or runtime allowlist.

**7a. Real managed initialization — qualified.** Choose a small package with a documented
initializer and exercise the implemented managed command lookup and attempt flow.

Completion: record fresh locked installation and initialization, unchanged reuse,
second-client attempt reuse, failure preventing new publication, and explicit
retry/rerun behavior. Include commands, versions, effects and cleanup. Fix any
integration defects with focused offline regression coverage. This complements
increment 4's external Git evidence; it does not replace it.

Qualified on 2026-11-14: Node 24.22.3 and npm TypeScript 5.9.3 passed this gate
on macOS arm64 with mise 2026.11.6. A distinct `tsc` initializer exercised managed
command lookup and created `tsconfig.json`. The
[replay harness and evidence](internal/initialization/testdata/qualification/managed/README.md)
cover unchanged zero-write apply, second-client reuse, failure blocking publication,
explicit retry, changed-input rerun and forced unchanged rerun. This qualifies
initialization, not AI-client discovery or MCP protocol behavior. No production
change was needed.

**7b. Additional backend recipes — qualified.** Select representative recipes that add a
meaningful difference from the existing mixed Node/Python/npm and native jq cases.
Candidates include a Python package backend or a backend with dependency sidecars;
choose from documented mise interfaces and a concrete use case.

Completion: for each chosen recipe, record resolution, locked fresh installation,
saved direct launch, unchanged reuse and missing-state failure without downloads.
State actual lock/integrity coverage and private-storage compatibility. Preserve
native locks unchanged and leave runtime/dependency resolution to mise. A failed
recipe check identifies a dependency limitation, an OpenLune boundary or a fixable
implementation gap; it does not reject an entire backend without evidence.

Qualified on 2026-11-14: Python 3.13.9, pipx 1.8.0 and
`pypi:httpie[uvx=false]` 3.2.4 passed this gate on macOS arm64 with mise 2026.11.6.
This recipe uses mise's documented inline selector to choose pipx. Its native
lock pins top-level versions and checksums for the Python and pipx archives;
it does not lock HTTPie's transitive dependencies or package hashes. The
[qualification record](internal/provision/testdata/qualification/7b-python.md)
includes the runnable recipe, successful checks and two failed uv-default recipes.
That historical locked workflow needed an installed resolver before resolution.
Milestone 7d replaces it with normal mise installation; the old evidence remains
a record of the behavior at that time. No backend-wide rejection was added.

**7c. Backend option declarations — deferred.** The qualified Python recipe
selects pipx through mise's documented `[uvx=false]` identifier syntax. The
existing tool/version list already represents that choice and includes it in
review and installation identity. No new option field is needed. Tool
identifiers and version requests continue to pass through to mise unchanged.
Add a declaration only when a real recipe demonstrates a requirement the current
model cannot represent, after settling its contract in the architecture. This
deferral does not block 7a or 7b.

Future completion gate: tests cover literal option values, unchanged reuse, changed options
invalidating the appropriate saved state, and concrete dependency errors. Qualify
the motivating recipe. Credential management and sharing
installations across changed recipes remain separate later work.

#### 7d. Remove dependency locking and simplify installation — current

OpenLune's dependency-locking workflow is removed. Apply installs declared MCP
tools through mise without a separate lock-resolution
phase, concrete-lock review or locked-install requirement. This replaces the
previous resolver-preparation proposal. Apply now uses normal mise installation.

The user-facing contract is runtimes, requested versions, packages and commands.
Review should answer what will be installed, what will execute and what needs
attention. Contributors should not need to understand dependency graphs, native
lock formats or resolver bootstrapping to set up an MCP server. Evaluate each
replacement abstraction and check against this intent; removing lock machinery
must reduce workflow complexity as well as change the installation command.

The manifest remains the shared declaration of requested tools and versions.
Mise resolves and installs them during approved apply. Local records retain the
observed installations and launch environment for unchanged reuse and direct
launch. Fresh installations may resolve different dependency versions; OpenLune
will no longer promise reproduction of a shared dependency graph.

Implemented scope:

1. Define the [installation contract](ARCHITECTURE.md#installation-and-launch--current),
   including recipe identity, local reuse and migration of existing state.
2. Remove explicit `mise lock`, `--locked`, shared `openlune.lock` management,
   portable dependency-lock records, sidecar preservation/checks and lock-review
   UI. Use mise's supported normal installation workflow; do not replace its
   resolution rules with OpenLune logic or introduce a resolver bootstrap phase.
3. Preserve review of declared packages, commands and effects, initialization
   before configuration publication, offline plan/verify, saved direct launch,
   and unchanged reuse without installation or writes. Keep private storage,
   executable checks and pinned mise acquisition integrity checks.
4. Update tests, examples and documentation. Provide explicit migration or repair
   guidance for old shared locks and lock-derived local records without silently
   deleting contributor files, adopting outputs or rerunning initializers.

Completion gate: offline tests cover fresh installation, unchanged reuse, changed
recipes, missing/invalid state, review-time changes, cancellation and failures.
Failed installation or initialization prevents new configuration publication and
reports retained effects. Verify and launch never install or download tools.
The real gate covers the previously failing uv-backed Python recipe plus existing
npm and native-tool recipes: fresh apply, saved launch, verify and unchanged
zero-write apply. Record resolved versions and host-specific limits without
claiming dependency locking. Preserve historical qualification evidence as such.
The walkthrough must show that a contributor can declare the required runtime,
package versions and initialization/launch commands, apply once, and use the
saved launch without managing dependency-resolution artifacts. Version requests
and literal command arguments must retain their declared meaning.

Qualified on 2026-11-14 on macOS arm64: the default uv-backed HTTPie recipe,
Node/TypeScript initialization and native jq passed fresh apply, saved launch,
verify and unchanged zero-write apply. Managed initialization also passed
second-client reuse, failure, explicit retry and rerun. The
[qualification record](internal/provision/testdata/qualification/7d-installation.md)
records versions, commands and limits. No new backend-options schema was needed.
Credentials, additional
hosts, HTTP transport and explicit upgrade/reinstall UX remain separate work.

### Increment 8: Contributor workflow simplification — planned

Outcome: let contributors change commands, recover from failed setup and choose
another client without unnecessary installations, repeated initialization or
manual bookkeeping. Each safeguard must protect a concrete outcome at a
proportionate cost. Removing dependency locks in 7d was a real simplification;
this increment addresses friction that remains in the implemented workflow.

The first five milestones follow the [product-experience audit](PRODUCT_EXPERIENCE_AUDIT.md)
performed against clean revision `ba05b5c02e0677c79ec2fd5cdf1236baaffba091`.
The audit reproduced these scenarios with the CLI, including real mise/jq
installation on macOS arm64. It did not establish new AI-client discovery,
MCP protocol or model-behavior qualification. Existing tests and documentation
describe current behavior; they do not justify retaining the restrictions.

Four further milestones address the follow-up audit of internal bookkeeping at
the same code revision, with the original milestone documentation present as
uncommitted changes. Fresh Python/uv/HTTPie and Node/TypeScript installations
succeeded through both OpenLune and direct mise. A per-package Python selector
also worked. Further probes confirmed unnecessary launch prerequisites, a rerun
for an overridden variable and a second approval after command discovery proved
reuse. A disposable build with only the pinned mise version changed demonstrated
upgrade invalidation; this was a simulation, not an actual released upgrade.

All milestones are unimplemented. Product outcomes below are planned; the
[technical decisions for increment 8](ARCHITECTURE.md#contributor-workflow-simplification--increment-8-open)
must be settled before changing the corresponding contracts. Increment 8 does
not depend on additional-host work. The milestones can ship independently;
8a and 8c must use the same meaning of a launch change. Coordinate 8a's record
transition with 8f's compatibility rules and 8h's initializer matching. Recheck
8b, 8c, 8g and 8i after record or preparation changes. Start with 8a and 8b
because they interrupt ordinary updates and setup recovery; settle 8f before
shipping any transition that would invalidate existing installations.

**8a. Preserve installations across launch-only changes — planned.** Changing
only jq's launch arguments currently installs the same version again, then
requires an explicit initializer rerun after installation has completed. Launch
settings participate in installation identity even though mise does not use
those settings to install tools.

Separate the decision to install tools from the decision to change a saved
launch. Reuse a valid environment when installation requirements are unchanged.
Changing launch arguments alone must not invalidate successful initialization.
Changes that actually affect the initializer's executable, effective environment
or declared inputs must retain meaningful rerun checks. Preserve literal tool
and version requests, command semantics and unchanged local reuse.

Completion: focused tests and a real managed workflow cover argument-only edits,
launch command selection, environment overrides and unchanged repeat apply.
Demonstrate zero tool installations for launch-only edits and no initializer
execution when its relevant inputs are unchanged. Changed installation requests
and meaningful initializer changes still receive review. Define and test the
transition from existing records without discarding working installations,
ownership or attempts merely because the representation changes. The tradeoff
is a focused record transition, not a general cache-sharing or migration framework.

**8b. Make acquisition failures safely retryable — planned.** A failed download
of mise currently leaves an installation directory without a launch record.
Repeating apply then fails before retrying the download and tells the contributor
to run apply again. No package code need have run for this repair burden to arise.

After a failure before package execution, restoring connectivity and repeating
apply should be sufficient. Distinguish that case from uncertain package effects
or invalid existing installations. When manual inspection is necessary, name the
exact affected directory and the safe next action. Preserve ownership and
initializer attempts; never suggest deleting them to bypass checks.

Completion: reproduce acquisition failure and cancellation, then successful
retry without manual state edits. Cover failures after package execution begins
separately and preserve their effects and actionable diagnostics. Verify that
working installations and contributor edits survive. Prefer avoiding premature
state or cleaning up known unchanged scaffolding; any added state must justify
its purpose. Automatic package rollback, general repair and crash recovery remain
outside this milestone.

**8c. Show every launch change in default review — planned.** Switching between
two already installed jq launch configurations currently displays only an update
and installation reuse. Default apply changes the command without showing it.

Show the proposed command, literal arguments and declared environment overrides
whenever a managed or external launch changes, including reuse of an existing
installation. Keep unchanged resources compact. Installation readiness must not
decide whether a behavioral change deserves review; hashes and internal record
paths remain details.

Completion: default plan and apply expose launch changes for new installations,
existing installations, reversions and external servers. Compare default and
detailed output, including escaped arguments and narrow terminals. Confirm both
views authorize the same work and preserve review-time change checks. This adds
information to existing review, not another confirmation stage. Reproduce the
original two-installation case as well as 8a's eventual reuse behavior.

**8d. Use one shared MCP declaration with a second client — planned.** Applying
an inherited-exposure MCP declaration to Copilot and then Claude currently fails
because their generated entries conflict. The error asks contributors to align
already identical manifests. Separate manifests and native names work around
the collision but undermine local client choice.

Make the error truthful immediately, then settle a native output strategy that
lets compatible declarations serve both clients without maintaining duplicate
manifests. Check documented native interfaces rather than assuming the current
rendering differences are unavoidable. Preserve explicit exposure requirements,
unmanaged entries, local edits and shared-input agreement. A genuinely unsupported
explicit request must still fail clearly; inherited exposure is the baseline
scenario for this milestone.

Completion: exercise the same manifest with both clients, in both apply orders,
including unchanged reuse, initialization reuse and later shared changes. Check
that the chosen output strategy does not introduce unintended duplicate server
launches or rely on guessed discovery precedence. Record native documentation
and attempt isolated client discovery/launch checks, distinguishing offline
coverage from runtime evidence. Plan the handling of existing conflicting or
duplicated outputs explicitly. If no faithful strategy is established, record
the concrete blocker and leave that outcome open; improved diagnostics alone
do not complete 8d. The tradeoff is native compatibility work, not silent
weakening of settings or a new manifest-copying workflow.

**8e. Run repository-relative external commands directly — planned.** An external
`command: ./scripts/server` currently fails, while `command: server` with
`env: {PATH: scripts}` runs the same executable. Contributors should not need to
alter PATH or hardcode a checkout location to express that intent.

Allow explicit repository-relative executable paths for external servers and
initializers. Resolve them against the canonical project root, review the selected
executable and save an absolute launch path. Keep executable-name PATH lookup and
absolute commands working. This does not add shell expansion or change managed
command discovery through mise.

Completion: temporary-project workflows cover relative server and initializer
paths, paths containing spaces, literal arguments, `-C`, missing or nonexecutable
targets and unchanged reuse. An invalid explicit path must not fall back to a
different PATH command. Plan and verify execute nothing; saved launch does not
look the command up again. Define link handling and path normalization without
adding restrictions unsupported by a concrete boundary. The tradeoff is an
explicit resolution rule, not a new execution abstraction.

**8f. Preserve compatible installations across integration updates — planned.**
Changing only OpenLune's pinned mise version in a disposable build caused saved
HTTPie and Node launches to fail and plan to propose fresh installations. The
packages and launch-record format were unchanged. Current validation requires
the recorded mise version and integration revision to equal the executable's
current constants, even when launch never invokes mise.

Separate installation provenance from compatibility with saved state. A change
to the package manager used for future installations must not by itself break
working launches, reinstall tools or invalidate successful initialization.
Require replacement only for an identified incompatibility, with a concrete
explanation and recovery path. Coordinate this with 8a without treating ordinary
OpenLune updates as requests to upgrade the contributor's packages.

Completion: an upgrade simulation reads and launches supported prior records,
reuses their installations and attempts, and installs new declarations with the
current integration. Cover a genuinely incompatible record or host separately.
Preserve executable/path checks and pinned-download integrity. The tradeoff is
maintaining readers for supported formats and explicit compatibility decisions,
not accepting arbitrary historical records or building a general migration system.

**8g. Check launch prerequisites independently of installation scaffolding — planned.**
Removing mise's private cache, state directory or generated empty configuration
file blocked saved OpenLune launch in the follow-up audit. HTTPie and Node still
ran directly with the saved executable, arguments and exact environment. Apply
also refused to proceed when the cache was absent.

Limit saved-launch checks to the state needed to honor the applied command and
its execution boundaries. Check installation-time configuration when an operation
actually needs mise. Missing disposable scaffolding must not force replacement
of a working installation. Preserve checks for required executables, runtime
paths and containment; do not assume every backend uses the same runtime files.

Completion: remove only disposable installation scaffolding in real managed
fixtures and demonstrate saved launch, offline verification and unchanged reuse
without downloads or tool installation. Missing real prerequisites must still
fail clearly. Any preparation operation that needs scaffolding must handle its
absence safely and preserve contributor edits. The tradeoff is defining checks
by their purpose, rather than retaining one broad completeness validator.

**8h. Match initialization on effective declared overrides — planned.** Changing
an external server's `MODE` value forced an initializer rerun even though
`initialize.env` overrode it with an unchanged value. The command, selected
executable and complete effective environment were identical. The persisted
digest nevertheless included the shadowed server declaration.

Do not invalidate successful initialization for a server override that the
initializer never receives. Keep the full declarations available for review,
while matching on their effective contribution to initialization. Preserve the
existing distinction between declared overrides and incidental inherited values;
hashing the full inherited environment would reintroduce terminal-session churn.

Completion: cover changed, added and removed shadowed server overrides, unchanged
reuse, meaningful effective changes, and executable selection through PATH.
Demonstrate no execution or attempt rewrite for irrelevant changes after the
matching-format transition. Test compatibility with previous successful attempts
and preserve explicit retry after failure or interruption. The tradeoff is a
focused matching transition, not additional execution history or broader hashing.

**8i. Ask for another initialization decision only when necessary — planned.**
After a successful TypeScript initializer, removing its saved command lookup
caused apply to rediscover the identical executable and ask for a second approval.
That review already said there were no configuration changes and initialization
would reuse its previous success. No initializer ran.

Reassess the need for approval after command discovery. Restoring preparation
metadata that confirms reuse must not demand another execution decision. For
fresh initialization, challenge whether the first approval already covers the
declared command in the declared managed environment. Another review needs
material execution information outside that approval, not merely a newly known
internal path. Preserve input rechecks and explicit retry/rerun decisions.

Completion: interactive and noninteractive workflows cover fresh initialization,
missing lookup metadata that resolves to reuse, material discovery changes,
refusal and retry/rerun requirements. Confirm that metadata recovery neither
repeats initializer effects nor prompts for an operation that will not run.
Document what warrants a second review and show the relevant change when one
is needed. The tradeoff is an explicit approval boundary, not persisted approvals
or weaker checks for changes during apply.

For each milestone, update the owning contracts, examples and recovery guidance.
Run focused checks and the full Go suite for implementation changes. Keep real
probes disposable and record tested versions and contexts. The combined gate is
a walkthrough of first setup, unchanged reuse, launch-only update, acquisition
failure/retry, second-client setup, a repository script, a compatible integration
update, disposable-cache loss and initializer lookup recovery. Include a fresh
Python/uv/package recipe with no preinstalled installer or warm cache and compare
it with normal mise installation. Justify any extra OpenLune prerequisite or
decision by the contributor outcome it protects. No step should require
understanding internal hashes or editing state for an ordinary supported action.
This increment does not add dependency locking, automatic adoption/deletion,
explicit upgrades, additional hosts, HTTP MCP or general process supervision.

### Increment 9: Additional hosts — planned

Outcome: run the configuration and managed MCP workflow on additional operating
system/architecture pairs. Add one host at a time; do not equate cross-compilation
or a downloadable mise binary with a working provisioning workflow.

**9a. Platform and local installation contract.** Build on 7d and increment 8's
installation and compatibility contracts. Identify host
assumptions in acquisition, environment construction, executable/path checks and
process handling. Settle how one shared manifest installs independently on each
host and how local records identify a compatible installation. Preserve existing
macOS arm64 behavior and define migration or repair guidance for local state.

Completion: architecture decisions and offline fixtures cover host selection,
missing installations and mismatched saved state. Keep offline plan/verify and
saved launch free of downloads. Platform differences stay in focused integration
points rather than package-specific rules. Multi-host shared locks are no longer
part of this milestone.

**9b. First additional host.** Linux amd64 is the proposed first target, subject
to documented mise support and access to a test host. Add pinned acquisition data
and the integration changes needed for that target. Keep other hosts explicitly
unimplemented rather than promising support from this proposal.

Completion: host tests cover acquisition integrity, private environment/path
handling and current macOS behavior. On the new host, record fresh apply → managed
initialization → actual client MCP launch → verify → unchanged zero-write apply.
Exercise missing executable/install-root failures and report tested recipes,
client version and limits. If runtime access is unavailable, report implementation
and qualification separately and leave this runtime gate open.

**9c. Further hosts as separate slices.** Select each next host from contributor
need, using 9b's completion checks. macOS amd64 and Linux arm64 are candidates.
Windows needs its own executable, environment, path, permission and cancellation
assessment; it is not an automatic consequence of adding release metadata.

Completion: each claimed host has its own implementation status, focused tests
and runtime evidence. Do not bundle all remaining platforms into one release gate
or treat these candidates as a permanent closed list.

## Open design questions

Settle each contract when its feature is implemented; examples are not schema commitments.

- Provisioning: backend options, explicit
  upgrade/reinstall behavior and more tested combinations. Increments 7–9 sequence
  installation, workflow simplification and host work. Lock refresh is superseded
  by 7d. Exhaustive installed-file drift detection remains deferred; current checks cover saved
  launch metadata and paths.
- Contributor workflow: increment 8 settles installation versus launch identity,
  acquisition retry behavior, complete launch review, shared MCP output strategy
  and repository-relative external commands. It also separates record compatibility
  from provenance, launch checks from installation scaffolding, and effective
  initializer inputs from declaration bookkeeping. Additional approvals need a
  material execution reason. Its planned outcomes do not change
  the current contracts until implemented.
- Portability: skill metadata, scoped instructions and additional capability
  families. Increments 5–6
  sequence skills and agent access; scoped instructions remain separate later work.
- Client lifecycle: explicit client removal or release of retained claims,
  runtime qualification of overlapping discovery, and explicit adoption/import.
- Later features: HTTP MCP and credentials, automations, additional distribution
  channels, and offline artifact-loading UX.

Saved executable plans, crash recovery, process supervision, and generic
rollback are deferred. Do not infer automation semantics or other unimplemented
behavior from the product feature list.
