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
[offline example](examples/offline/README.md) for the currently runnable subset.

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
readable tree of project instructions, named agents and MCP servers for the
selected client. Show useful agent descriptions, configured or inherited model,
effort and tool access, and whether resources will be added, updated or left
unchanged. Keep server tool exposure distinct from agent access. Describe
installation and initialization as preparation of the environment.

`plan` previews the intended environment. `apply` reviews it and reports what
was configured or prepared. `verify` reports whether the declared environment's
managed configuration and prerequisites match local state. These commands do not
claim that an AI client discovered the resources or that a server is running.

Use `--details` for full technical review: generated file diffs, internal JSON,
native mappings, installation information, ownership changes and exhaustive
compatibility disclosures. The default view consolidates routine caveats and
keeps concise, relevant notices. Always surface actionable failures, retained
resources that may still affect the environment, and work requiring approval.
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
| 5. Repository skills | Planned: local skill sources, native rendering and owned publication. See [5a–5c](#increment-5-repository-skills--planned). |
| 6. Agent tool access | Planned: additional capability families, explicit MCP-tool references and client-native tool additions as separate milestones. See [6a–6c](#increment-6-agent-tool-access--planned). |
| 7. Provisioning coverage | 7a and 7b qualified the original workflow. 7c is deferred because existing identifier syntax represents the needed option. 7d implements normal installation without dependency locking, with current Python/uv, npm and native-tool qualification. See [7a–7d](#increment-7-provisioning-coverage). |
| 8. Additional hosts | Planned: platform and local installation contracts, then one additional host at a time. See [8a–8c](#increment-8-additional-hosts--planned). |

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
explicit rerun may repeat unchanged inputs after repository changes. Increment 7a
adds a [managed TypeScript initializer check](internal/initialization/testdata/qualification/managed/README.md)
alongside increment 4's external Git evidence.

## Broader support sequence

The former increment 5 is split into increments 5–8 below. Increment 7's status
and evidence are recorded separately; increments 5, 6 and 8 remain planned.
Start skills work with 5a, then complete the skills workflow before expanding
agent tool access. Each milestone should produce a reviewable change with its own completion
checks. Contract milestones settle the named decisions before dependent code is
implemented; this plan does not itself accept new manifest fields. The
[open technical contracts](ARCHITECTURE.md#broader-support-contracts--open)
identify the decisions to resolve for each area.

Increments 7 and 8 can proceed independently of skills and agent tools. Host work
does not require support for every mise backend. Within increment 6, MCP access
and native additions can follow the existing capability resolver without waiting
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

### Increment 5: Repository skills — planned

Outcome: maintain a local skill directory once and publish it for the selected
client through plan → apply → verify. Target the existing Copilot CLI and Claude
Code adapters, reporting concrete differences instead of assuming identical
discovery or invocation behavior. Remote skill installation and skill dependency
management are outside this increment.

**5a. Source and metadata contract.** Check the supported skill interfaces for
both clients, then settle the small metadata contract in the architecture. Define
which values come from the manifest and which come from `SKILL.md`, resource
identity, source-tree boundaries, and treatment of supporting files. Keep native
names separate from ownership identities. Do not reuse agent prompt handling
without deciding how skill frontmatter is interpreted.

Completion: the contract identifies native discovery paths and concrete limits;
loader/spec tests cover a skill-only manifest, multiple skills, malformed metadata,
source containment, and independent copies of resolved source data. Supporting
assets and executable scripts have an explicit policy. Loading executes nothing.

**5b. Native rendering and review.** Render the agreed skill representation for
each adapter. Show source-to-output mappings, metadata, inherited behavior and
client differences in the review. Keep compilation deterministic and free of
file writes or process execution.

Completion: version-attributed native fixtures cover both clients, literal skill
content, supporting files, native-name/path collisions and settings that cannot
be represented faithfully. Tests distinguish invalid declarations from adapter
limitations. No skill is silently weakened or dropped.

**5c. Publication, ownership and discovery evidence.** Connect skills to the
existing writer and multi-client ownership model. Review every generated file,
protect unmanaged and locally edited destinations, and retain removed outputs
under the current policy. Explain that retained skill files may remain discoverable.
Do not add directory takeover or automatic cleanup as part of skills.

Completion: workflow tests cover fresh apply, verify, unchanged zero-write apply,
source edits and additions, removed files and skills, second-client use, conflicting
shared output, review-time changes and publication failure. Add a runnable local
example and a discovery/invocation smoke procedure for each client. Record which
procedures ran and their results; only successful actual runs qualify runtime
behavior. Applying or verifying a skill never executes its scripts.

### Increment 6: Agent tool access — planned

Outcome: express useful agent access beyond the current read/find/search subset
without conflating built-in capabilities, MCP server exposure and agent grants.
The exact declarations and composition rules must be settled in the architecture
before their implementation. Each milestone can ship separately.

**6a. Additional portable capability families.** Choose one concrete family at
a time after reviewing both clients' native tools. File changes and command
execution are candidates, not a committed capability vocabulary. Describe what
each native tool grants and disclose where a capability cannot be isolated.

Completion: focused resolver/adapter tests cover exact grants, combined native
tools, duplicates, omitted and empty requests, client replacement semantics and
requests that would grant more than requested. Review shows the resulting native
tools. Add evidence and limits for each implemented family; do not introduce a
generic shell fallback or claim a universal permission sandbox.

**6b. Agent access to declared MCP tools.** Let agents refer to specific tools on
declared servers using stable server identities. Preserve the distinction between
what a server exposes and what an agent may use. Decide how these references
compose with explicit and inherited built-in tools before accepting the syntax.

Completion: tests cover multiple servers, native server renames, unknown server
IDs, references excluded by explicit exposure, omitted exposure, empty requests,
and each client's supported native mapping. Plan remains offline and never
queries a running server to discover tool names. No namespace wildcard may replace
an exact grant. Record actual agent/tool availability when tested and disclose
unverified tool existence and runtime behavior.

**6c. Client-native tool additions.** Add an explicit client-specific route for
native tools that have no portable capability equivalent. Settle whether and how
additions combine with inherited defaults, portable capabilities and MCP grants;
do not infer those choices from a field name.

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

### Increment 8: Additional hosts — planned

Outcome: run the configuration and managed MCP workflow on additional operating
system/architecture pairs. Add one host at a time; do not equate cross-compilation
or a downloadable mise binary with a working provisioning workflow.

**8a. Platform and local installation contract.** After 7d, identify host
assumptions in acquisition, environment construction, executable/path checks and
process handling. Settle how one shared manifest installs independently on each
host and how local records identify a compatible installation. Preserve existing
macOS arm64 behavior and define migration or repair guidance for local state.

Completion: architecture decisions and offline fixtures cover host selection,
missing installations and mismatched saved state. Keep offline plan/verify and
saved launch free of downloads. Platform differences stay in focused integration
points rather than package-specific rules. Multi-host shared locks are no longer
part of this milestone.

**8b. First additional host.** Linux amd64 is the proposed first target, subject
to documented mise support and access to a test host. Add pinned acquisition data
and the integration changes needed for that target. Keep other hosts explicitly
unimplemented rather than promising support from this proposal.

Completion: host tests cover acquisition integrity, private environment/path
handling and current macOS behavior. On the new host, record fresh apply → managed
initialization → actual client MCP launch → verify → unchanged zero-write apply.
Exercise missing executable/install-root failures and report tested recipes,
client version and limits. If runtime access is unavailable, report implementation
and qualification separately and leave this runtime gate open.

**8c. Further hosts as separate slices.** Select each next host from contributor
need, using 8b's completion checks. macOS amd64 and Linux arm64 are candidates.
Windows needs its own executable, environment, path, permission and cancellation
assessment; it is not an automatic consequence of adding release metadata.

Completion: each claimed host has its own implementation status, focused tests
and runtime evidence. Do not bundle all remaining platforms into one release gate
or treat these candidates as a permanent closed list.

## Open design questions

Settle each contract when its feature is implemented; examples are not schema commitments.

- Provisioning: backend options, explicit
  upgrade/reinstall behavior and more tested combinations. Increments 7–8 sequence
  installation and host work. Lock refresh is superseded by 7d. Exhaustive
  installed-file drift detection remains deferred; current checks cover saved
  launch metadata and paths.
- Portability: skill metadata, scoped instructions, agent MCP-tool references,
  native-tool additions, and additional capability families. Increments 5–6
  sequence skills and agent access; scoped instructions remain separate later work.
- Client lifecycle: explicit client removal or release of retained claims,
  runtime qualification of overlapping discovery, and explicit adoption/import.
- Later features: HTTP MCP and credentials, automations, additional distribution
  channels, and offline artifact-loading UX.

Saved executable plans, crash recovery, process supervision, and generic
rollback are deferred. Do not infer automation semantics or other unimplemented
behavior from the product feature list.
