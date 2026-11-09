# OpenLune — product and design brief

Status: design decisions and proposals from the manifest-design discussion, summarized 2026-11-06 and refined through increment 1 on 2026-11-08. These are intended product interfaces, not a claim that the commands or integrations are implemented.

This document replaces the earlier proposed v0.1 implementation contract. The discussion deliberately expanded the product beyond its instructions-only, Copilot-only configuration slice. Distinguish decisions below from proposals and unresolved details; do not silently turn an example into a tested compatibility guarantee.

## 1. Product direction

The project is named OpenLune. Use `openlune` for the executable, Go package and module paths, shared manifest directory, lockfile basename, and `.openlune/` local state. Retain only the current OpenLune icon and wordmark; superseded artwork and former-name references have been removed.

Brand artwork (selected 2026-11-09): the wordmark at `assets/wordmark.svg` spells `OpenLune` in custom mixed-case geometric lettering, following the Lunar Precision / Soft Geometry direction. It uses rounded curves, a 10-unit stroke, aligned visible capital tops and baselines, and shared geometry for repeated lowercase n/e letters. The L/u spacing is optically tightened by 4 units. Its viewBox includes 12 units of clear space around the visible artwork, including the p descender.

The README uses `assets/wordmark-readme.svg`, a copy of the master wordmark with a 380-pixel intrinsic width and proportional height. Keep its geometry, gradient, and viewBox synchronized with `assets/wordmark.svg`; only the intrinsic dimensions differ.

The square icon at `assets/icon.svg` is the selected fuller swept L with a circular moon, not the standalone crescent exploration. Its 14-unit upright flows into a broader, upward-curving tapered foot; the moon is centered at (42,39) with radius 14. The icon deliberately has more weight and a different foot from the wordmark's L. Its square viewBox retains the approved compact framing.

Both assets use the same vertical periwinkle-to-blue-violet gradient (`#A4A2ED` to `#5654B5`, y=0 to y=100) on a transparent background. The icon moon reuses those color stops in its own vertical gradient spanning its diameter (y=25 to y=53), adding depth without changing the palette. The same artwork is intended for light and dark surfaces, with no theme-specific recoloring. SVG geometry is self-contained and font-independent. These assets replace the former uppercase ribbon wordmark and ribbon L icon; exploratory alternatives remain outside the repository.

OpenLune is a FOSS CLI for declaring, reviewing, provisioning, and reproducing AI development setups in a repository. Teams maintain shared instructions, agents, skills, and MCP server definitions. Contributors choose a supported AI client, and OpenLune generates its native configuration.

The central balance is portability with native meaning:

- Maintain shared instructions and settings once wherever faithful translation is possible.
- Preserve explicit requirements rather than silently weakening them for a client.
- Allow optional client-specific enhancements in the manifest.
- Make inherited defaults, native mappings, compatibility limits, and planned execution visible.
- Automatically provision MCP packages and required runtimes. This is a major product feature, not deferred merely to preserve the original v0.1 boundary.

The README describes the intended finished product. Automations remain part of that vision, but this thread did not settle their schema, execution model, or implementation. Do not invent those details or treat the feature list as proof of implementation.

## 2. Repository layout and manifest style

Default layout:

```text
openlune/
  manifest.yaml
  instructions.md
  agents/
    reviewer.md
  skills/
    review-checklist/
      SKILL.md
.openlune/                   # Local choices, ownership, and recovery records
```

Use `openlune/manifest.yaml` as the default manifest. Source paths resolve relative to the manifest. The default directory layout is a convention, not a requirement; an explicit manifest-path option should support other layouts. Native output paths resolve relative to the target repository.

Use named sections for resource types, with map keys as stable resource IDs. Avoid repeating `kind`, `spec`, and `id`. Use a quoted format version such as `version: "0.1"`; it is independent of the OpenLune release version.

For named resources, the native name defaults to the map key. An optional `name` override is useful only when they differ. IDs represent ownership identity: renaming an ID must not silently adopt an existing artifact.

Project-wide instructions are a singleton:

```yaml
instructions:
  source: instructions.md
```

There is no redundant `project` key. The singleton itself supplies its ownership identity. Scoped instruction syntax remains open.

## 3. Representative manifest

This example combines the agreed direction. Capability mappings, package compatibility, initialization behavior, and native output must still be qualified against actual client and package versions.

```yaml
version: "0.1"

instructions:
  source: instructions.md

agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    capabilities:
      - files.read
      - files.find
      - files.search

mcp:
  codegraph:
    install:
      package: npm:@colbymchenry/codegraph
      version: "1.6.0"
    initialize:
      command: codegraph
      args: [init, --local-only]
    transport: stdio
    command: codegraph
    args: [serve, --mcp]
    tools:
      - codegraph_explore
```

The CodeGraph version follows the README example, not a latest-version recommendation. Verify that exact release's package, runtime requirements, commands, and advertised tools before treating this as a runnable fixture.

Registering an MCP server and selecting its exposed tools does not automatically grant those tools to every agent. The reviewer above declares file capabilities only. The agent-level syntax for referencing MCP tools remains to be finalized.

Skills retain named declarations pointing to skill directories, for example `skills.review-checklist.source: skills/review-checklist`. Their portable versus native metadata contract needs further design; do not automatically apply the agent Markdown rules to `SKILL.md`.

## 4. Client selection belongs to the contributor

Terminology decision: use “AI client” for an AI tool or harness such as Codex, Claude Code, or Copilot CLI, distinct from a model vendor. An “adapter” is OpenLune’s software integration that translates resolved configuration for a client. Use `--client` for contributor selection, `clients` for manifest client-specific settings, `client.ID` for client identities, and `adapter.Adapter` for the integration contract. The shared manifest does not require a client selection; the earlier mandatory integration selector is superseded.

Use specific integration names such as `copilot-cli` and `claude-code`. Do not conflate different surfaces of the same vendor.

Resolve the client in this order:

1. Explicit `--client` argument.
2. A saved local choice for this repository.
3. An interactive selection if no choice exists.

In a noninteractive environment, fail with an actionable message when no client is selected. Installed clients may inform suggestions but must not trigger silent selection. Remember the selection locally under `.openlune/`; do not commit a contributor's choice into the shared manifest.

A saved plan binds to a concrete client. Supporting multiple simultaneously applied clients and their interactions is an open design question.

Project-wide instruction destinations discussed:

| Client | Default native output |
| --- | --- |
| Copilot CLI | `.github/copilot-instructions.md` |
| Claude Code | `CLAUDE.md` |

Claude Code also supports `.claude/CLAUDE.md`; root-level `CLAUDE.md` is the proposed OpenLune default. File placement alone does not prove that a client loaded the configuration.

## 5. Shared agent instructions, configuration in YAML

Maintainers should not need a separate native agent profile for every client.

- The manifest owns agent description, capabilities, model settings, client overrides, and provisioning declarations.
- `agents.<id>.instructions` points to Markdown containing the agent's task and behavioral guidance.
- OpenLune generates native frontmatter and combines it with the Markdown body.

This supersedes the original whole-native-agent-file `source` design. Instruction content can be reused by agents with different settings. The loader rejects leading YAML frontmatter in agent instruction files and explains how to move it into the manifest, avoiding competing configuration sources.

Client-specific values belong in the manifest too. Proposed shape:

```yaml
agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    capabilities: [files.read, files.find, files.search]
    clients:
      claude-code:
        model: sonnet
        effort: high
        nativeTools: [LSP]
```

Model and effort belong exclusively under `agents.<id>.clients.<client>`; there are no shared agent-level model or effort settings. The loader accepts nonblank strings without substituting values; compatibility still requires validation against the actual client/model/version before compilation can succeed. Native overrides must not be accepted as arbitrary unvalidated fields. Client capability lists replace the shared list rather than implicitly append. The separately named `nativeTools` proposal intentionally adds explicit native access to the shared capability baseline.

`nativeTools` is a proposed escape hatch, not a finalized schema. In the example, LSP is an optional Claude enhancement. Copilot receives only the shared capabilities. If code intelligence is essential to the agent's job, it must become a shared, verified capability requirement rather than a hidden dependency in one client override.

## 6. Portable capabilities, not universal permissions

Use namespaced capabilities rather than the earlier flat `read` / `search` / `execute` vocabulary:

```yaml
capabilities:
  - files.read
  - files.find
  - files.search
```

Tool availability, approval requirements, filesystem scope, execution restrictions, and sandbox enforcement are separate concerns. OpenLune's capability mapping does not create a universal security or permission system. For example, removing an editing tool while allowing unrestricted shell execution does not make an agent read-only.

Mapping rules:

1. Explicit capabilities are requirements. Unsupported mappings produce actionable validation errors before mutation.
2. Never silently grant broader access. File search must not be implemented by granting unrestricted shell execution.
3. Evaluate the full capability set of each native tool. A combined find/search tool may satisfy a request for both capabilities, but not a request for only one without granting extra access.
4. Show exact granted native tools and optional additions in plans.
5. Do not introduce implicit namespace wildcards that grow as capabilities are added.
6. Record supported client versions, operating systems, execution contexts, side effects, and enforcement limitations for each mapping.
7. Native workflow mechanisms do not all need portable equivalents. Client-injected mechanisms must be disclosed; reject contexts where they contradict an explicit restriction.

Settled schema semantics: absent `capabilities` preserves inheritance from client defaults; `capabilities: []` requests no optional tools. The loader preserves that distinction and rejects unknown capabilities. Native rendering, default grants, and zero-tool behavior still require client qualification; accepting these inputs does not establish runtime support.

Candidate families discussed: `files`, `notebooks`, `code`, `shell`, `web`, `agents`, `tasks`, `execution`, `planning`, `worktrees`, `skills`, `mcp.resources`, `schedules`, `interaction`, `publishing`, and `review`. This is exploratory vocabulary, not a supported capability catalog. Promote individual capabilities only after comparing and testing implementations.

## 7. What reproducibility means

Promise to reproduce the declared setup and make local variation visible.

- Configuration reproducibility means equivalent managed configuration for the same declared inputs, selected client, adapter compatibility, and locked dependencies.
- Execution conditions can still vary by inherited model, effort, session permissions, account access, external services, and client behavior.
- Identical AI output is not promised.

Omitted model/effort settings intentionally inherit client or session defaults. Plans must identify that inheritance rather than imply a pinned model. Explicit settings must be honored or rejected, never silently substituted. Client independence permits intentional variation; hidden variation is the problem.

## 8. MCP provisioning through mise

Delegate installation to mise rather than building a general package manager, runtime resolver, and package-recipe ecosystem inside OpenLune.

Both `install` and `initialize` are optional. Without `install`, resolve the declared command from the external execution environment, diagnose missing prerequisites, and leave installation ownership with the user. An explicit `initialize` may use that external executable; omitting it means no initialization command runs.

Use `install.package`, preferred over `install.tool` to avoid confusion with MCP tools. Its value identifies the installation source, such as:

| Package form | Purpose |
| --- | --- |
| `npm:<package>` | Node command-line package |
| `pypi:<package>` | Python application |
| `dotnet:<package>` | NuGet .NET tool package |
| `github:<owner>/<repository>` | Prebuilt GitHub Release distribution |

GitHub Releases are distinct from the GitHub Packages registry. Not every repository or library is installable as a CLI. Java runtime installation and acquisition of a Java application's JAR/distribution are separate requirements.

The proposed `install.requires` map declares compatible prerequisites such as Node, Python, uv, or a .NET SDK/runtime. `install.options` exposes supported backend-specific settings, such as archive selection and executable paths. Exact schemas, prerequisite inference, allowed options, and lockfile serialization remain open; the lockfile location and workflow are specified in section 11. Do not assume a newer runtime can run every older tool.

Each MCP server has its own resolved execution environment. Servers may require different runtime versions without changing the contributor's global environment. Mise may reuse compatible installations internally, but one server's resolution must not change another's runtime selection.

OpenLune should translate declarations into controlled mise configuration, resolve and preserve exact versions and supported dependency locks, and launch using the selected tool environment. Do not modify unrelated personal or project mise configuration. Pin and test mise behavior, including configuration discovery and implicit-install behavior at launch. A top-level package version alone does not guarantee a locked transitive dependency graph.

CodeGraph supports a standalone release bundle containing its runtime as an alternative to npm. A `github:colbymchenry/codegraph` installation may need platform-specific archive options. The thread verified a documented stdio MCP launch, not an HTTP MCP endpoint. HTTP remains a desired future transport whose implementation and example need separate evidence.

## 9. How OpenLune obtains mise

Decision: download mise on demand, rather than shipping it alongside OpenLune or embedding it inside the executable.

- Each OpenLune release specifies a tested mise version and trusted per-platform digests.
- During an explicit apply, lock, or future provision operation, reuse the verified managed binary if present; otherwise download, verify, and publish it atomically under private OpenLune storage.
- Handle concurrent first-use installation and interrupted downloads safely.
- Use the managed executable by absolute path rather than whichever mise is on `PATH`.
- Validation and planning do not trigger downloads.
- Provide a documented way to supply the verified binary for offline environments; exact interface remains open.

This keeps OpenLune a small single executable while automating setup. The first provisioning requires network access unless artifacts are already available. Mise is an implementation dependency and does not need a top-level user-facing manifest setting.

## 10. Server initialization and launch

`install` prepares the package and runtimes. Optional `initialize` prepares the repository:

```yaml
initialize:
  command: codegraph
  args: [init, --local-only]
```

Initialization contract:

- Execute after installation, from the repository root, in the provisioned environment.
- Pass a command and argument vector directly; no implicit shell evaluation.
- Record successful completion locally so ordinary apply does not repeat initialization.
- Failed or interrupted steps remain incomplete; report partial effects before retrying.
- Changed commands or installed versions invalidate the receipt and require an explicit rerun decision.

Bind each successful receipt to the repository, server ID, initialization command/arguments, and resolved installation identity (or the recorded executable identity for an externally supplied command). Do not treat an existing directory as proof of completion. Known pre-existing initialization state, missing receipts for previously managed initialization, and interrupted attempts require an explicit recovery/rerun decision; do not blindly retry a potentially destructive command. Generic initialization cannot reliably detect every prior external side effect. Explain that limitation and show the command before execution. The exact recovery/rerun CLI remains a prerequisite for the initialization milestone. Do not promise rollback of arbitrary command effects.

The selected AI client launches a stdio server when needed through the generated configuration. OpenLune provisions and initializes it; this does not imply an OpenLune background process supervisor. The exact launcher implementation remains open, but it must use the applied installation and runtime environment rather than an unrelated executable on `PATH` when `install` is declared.

Launching must never download packages, resolve new versions, or run initialization implicitly. Missing or invalid managed installations fail with instructions to run `openlune apply`. External executables retain their documented environment-dependent behavior. With unchanged inputs, intact installations, valid receipts, and unedited outputs, repeated apply performs no installation, initialization, or configuration writes.

## 11. User workflow

Normal onboarding:

```sh
openlune plan --client copilot-cli
openlune apply
```

`--client` is optional under the selection rules above. `plan` remembers the selection locally, so it is read-only with respect to target configuration and execution, but not strictly free of all local writes. This intentionally revises the original blanket no-write plan requirement; the planning computation itself remains pure.

`plan` is offline and never executes package or initialization code. It previews configuration changes, capability mappings, inherited settings, and declared installation/initialization work. With valid lock data, it shows exact package/runtime versions and artifacts. Missing dependencies are planned work, not necessarily blockers. Missing or stale resolution data is labeled **unresolved**, never presented as an exact installation plan.

Use `openlune/openlune.lock` beside the default manifest for shared resolution data (or `openlune.lock` beside a custom manifest). Commit it with the manifest. Preserve supported native dependency-lock data alongside it as needed; exact serialization is an implementation detail to specify before provisioning. Record the platform, backend/recipe identity, selected versions, artifact integrity, and whether transitive dependencies are fully locked. Never claim full reproducibility for a version-only lock.

`apply` has a preparation phase and an execution phase:

1. Validate the manifest, source files, selected client, and native targets; reject known conflicts before provisioning.
2. Reuse valid locked resolutions. When needed, resolve registry/release metadata and prepare a candidate lock. On first use this may download and verify the pinned mise executable. These preparation effects must be disclosed; they do not include server initialization or installing the declared server packages.
3. Present the resolved plan, including candidate lock changes, exact versions, downloads, supported integrity checks, initialization commands, and native configuration changes. Ask for confirmation.
4. Acquire the repository apply lock, recheck reviewed inputs and target preconditions, install dependencies, initialize servers, then publish native configuration and applied bindings. Revalidate native targets after external commands before writing them. Journal completed stages and commit approved lock data without claiming that arbitrary external effects are transactional.

The earlier `plan` output is advisory; the confirmed apply plan is authoritative. If a package backend needs additional runtime installation or executable build steps merely to resolve dependencies, it must surface a separate preparation operation for approval, or block with an actionable diagnostic. It cannot hide execution behind “metadata resolution.” First support backends for which this boundary can be demonstrated.

Stop before publishing new client configuration if installation or initialization fails. Keep completed managed installations reusable and report initialization effects and recovery requirements. A retry must not silently repeat an ambiguous initialization.

An explicit `openlune lock` command resolves dependencies and writes reviewed lock data without applying client configuration or initializing servers. It follows the same preparation boundary. It is useful for maintainers and exact-review workflows, but is not required for ordinary interactive onboarding. Existing valid locks remain unchanged unless the manifest requires a new resolution or the user explicitly requests an update.

Saved plans remain optional:

```sh
openlune lock                       # Only needed when resolution is absent/stale
openlune plan --out plan.json
openlune apply --plan plan.json
```

`plan --out` requires sufficient valid resolution data for the selected platform; unresolved previews cannot become executable saved plans. Plans bind to client, adapter identity, repository, manifest, sources, lock data, ownership, initialization receipts, and observed native targets. Apply recomputes allowed operations and rejects tampered or stale plans before executing package/setup operations. Do not silently re-resolve or update a saved plan. Replacing caches does not permit changing the locked artifact identity.

Noninteractive apply requires explicit `--yes`, including with a saved plan. It approves the declared operation but does not bypass conflicts, compatibility failures, integrity checks, or stale-plan validation. Missing client selection and ambiguous recovery remain errors. An optional standalone `provision` command can come later; normal onboarding uses `plan` and `apply`.

## 12. Safety and implementation foundations retained

The discussion changes product scope; it does not authorize careless reconciliation.

- Preserve unmanaged native configuration and detect local edits to owned artifacts.
- Never infer ownership from matching bytes, silently adopt existing files, or automatically delete removed resources.
- Centralize native configuration writes behind path containment, ownership checks, stale-input validation, locking, and recovery records.
- Preserve unrelated entries in shared JSON documents.
- Keep planning logic pure and separate from provisioning and filesystem execution.
- Use official client documentation and version-attributed fixtures; do not invent native fields or promise capabilities from documentation alone.
- Test in temporary repositories and fake home directories, never contributors' real agent configuration.
- Keep an offline instructions-only example even though the main README showcases provisioning.
- Report unimplemented commands honestly.

Existing native configuration is protected even when its bytes match generated output. Initially, an unowned destination blocks apply with the exact conflicting path or JSON entry. Do not add an implicit adoption, merge, or overwrite mode. Users can review and explicitly relocate/remove their own conflicting configuration before replanning, or use a clean checkout. Generated files committed to Git will likewise be unowned on a fresh clone. Document that limitation and recommend committing manifest/source/lock inputs rather than generated outputs until an explicit adoption design is implemented. State loss must not trigger automatic takeover.

The repository is initialized as the root Go module `github.com/dominikbraun/openlune`, requiring Go 1.27.3. The initial scaffold implements CLI routing, the delegating application service, adapter registration, and in-memory contracts. Workflow services and both adapter compilers explicitly return unsupported errors; strict manifest loading and local selection persistence are implemented as internal foundations. Reconciliation, native writes, ownership persistence, provisioning, and initialization are not implemented. Keep client adapters, capability mapping, mise integration, initialization, and guarded file application as separate internal responsibilities. Centralize native writes; installing packages and running initialization are separate journaled phases with different recovery guarantees.

Agreed architecture foundation (workflow behavior remains unimplemented):

- An `OpenLune` application service exposes command operations such as plan, apply, and verify, delegating to specialized services. A separate CLI package handles arguments, presentation, and confirmation; the entry point wires dependencies.
- Client-independent specs are distinct from manifest loading and validation. A `client` package defines client identities; an `adapter` package defines the integration contract, with concrete integrations in separate implementation packages.
- Adapters compile resolved specs into desired native artifacts and structured disclosures, including exact capability mappings, granted tools, inherited settings, and compatibility limits. Compilation is deterministic and performs no filesystem writes, downloads, or process execution.
- Adapters return desired configuration rather than writing native files. Planning compares that configuration with observed targets and ownership; verification inspects managed state; application executes reviewed operations through the centralized guarded writer. Adapter compilation does not itself establish ownership or authorize mutation.
- Compilation may be composed from finer-grained agent, skill, instruction, and capability-mapping components. Whether capability mapping is a separate adapter-interface method remains open; compilation must report its mapping so planning can display the actual grants. This architecture does not finalize skill specs or expand qualified resource support.
- Implementation packages start under `internal/`; a public Go API is not required for the CLI foundation. `cmd/openlune` wires the application service and command services. The initial adapter contract is `Definition() Definition` and `Compile(spec.Setup) (Compilation, error)`. The registry requires explicit, unique integration identities and never chooses a default. Both concrete integrations currently advertise no qualified resources or client contexts.
- Specs and artifacts are in-memory Go contracts, not a manifest or persistence schema. The initial shapes represent instructions, agents, and desired whole files; shared-document edits require a separate structured representation before support is added. Omitted capability lists and model/effort settings remain distinguishable from explicit values without implementing unqualified client behavior. Skill, MCP, and provisioning specs remain deferred to their design and qualification boundaries.
- The CLI currently accepts plan/apply/verify routing with `--manifest` and `--client`. It uses the working directory supplied by the entry point as the target root; ancestor repository discovery is not implemented. Local client selection and persistence exist internally but are not wired into these unsupported commands. Workflow invocations fail explicitly without mutating configuration. Apply confirmation, saved-plan flags, executable plan bindings, and guarded execution must be implemented together before apply can succeed.

The original M0–M4 schedule, mandatory saved-plan workflow, native-only agent profiles, single fixed client, and prohibition on provisioning during apply are superseded. AGENTS.md now links to this brief. The root openlune.yaml is an illustrative template for the new layout, not a complete runnable fixture with source files.

## 13. Implementation sequence and acceptance gates

Start implementation now in these increments; later product questions do not block earlier slices.

| Increment | Deliverable | Required evidence |
| --- | --- | --- |
| 1. Contract and fixtures | Strict schema for the first slice, complete offline source fixture, local client selection, recorded Copilot CLI and Claude Code compatibility | Unknown fields/versions, duplicate keys, unsafe paths, and invalid declarations fail; no client configuration or external execution during validation |
| 2. Portable configuration slice | Instructions and reviewer rendering for both clients; plan/apply/verify with ownership, locking, and recovery | Create → verify → no-change plan for both clients; explicit file capability mappings and inherited settings visible; incompatible mappings rejected |
| 3. Provisioning slice | Verified on-demand mise acquisition, lock resolution, one qualified CodeGraph installation backend, exact managed launch environment | Fresh-machine installation/replay; missing/corrupt artifacts fail safely; different server runtime requirements coexist; launch never installs implicitly |
| 4. Initialization slice | Initialization receipts, rerun/recovery interface, full apply orchestration | Failed/interrupted initialization prevents new configuration publication; successful unchanged initialization never repeats; ambiguous retries require resolution |
| 5. Broaden qualified support | Skills, additional capability mappings and package backends, then other explicitly designed features | Each new feature has client/version fixtures and preservation/replay tests before being advertised as supported |

The initial supported resource subset must reject unimplemented declarations honestly. Do not silently accept the full README example before provisioning and initialization exist. Keep that example as the intended product workflow and provide a separate runnable offline fixture from the first increment.

Cross-cutting acceptance criteria:

- Unmanaged collisions and local edits block replacement, including identical unowned bytes and modifications to shared documents.
- Removed resources retain their artifacts and ownership records; no automatic deletion.
- Unchanged inputs converge: no package reinstall, initialization rerun, or native rewrite on subsequent apply.
- Saved-plan changes to any bound input, tampering, and target races are rejected before execution; target state is checked again after external commands.
- Invalid checksums, interrupted extraction, unsafe archive paths, and concurrent installation never publish a partial usable installation.
- Inject failures at native-write, journal, and ownership-state boundaries. Recovery restores only artifacts that still match the interrupted transaction's writes; intervening user edits are preserved.
- Configuration recovery does not claim rollback of initialization side effects. Partial execution has a clear, durable report.
- Fake homes and temporary repositories isolate all tests from contributor settings. Ordinary tests need no paid model calls; real download/client tests are explicit integration checks.
- A qualified fresh-machine replay using the same committed inputs and selected client produces equivalent managed configuration and a subsequent no-change plan. Runtime identities and any partial locking limits are reported.

## 14. Decisions needed at each implementation boundary

Increment 1 decisions and evidence are recorded in section 15. Compatibility fixtures are version-attributed offline references, not runtime qualification. Before increment 2 advertises client support, qualify the exact client versions, hosts, and execution contexts, including full tool footprints, inherited settings, and explicit empty capabilities.

Before provisioning, specify mise version/platform digests, backend options, prerequisite selection, lock serialization, resolver preparation effects, and the managed launcher. Test external executable resolution separately from managed packages. Before initialization, settle receipt validation and explicit retry/recovery commands.

Later design work, which does not block the initial slices:

- Agent-level MCP tool references and the distinction between server exposure and agent access.
- Final native-tool escape-hatch syntax and additional capability families.
- Skills portability and metadata rules.
- Simultaneous multi-client application, switching clients, and overlapping instruction discovery. Do not delete a previous client's outputs or promise isolation when switching; diagnose the overlap until qualified.
- Explicit ownership adoption/import for existing repositories.
- Remote HTTP MCP, credentials, and automation execution models.
- Additional hosts/backends, distribution channels, and offline artifact-loading UX.

Useful official evidence consulted during the discussion; recheck and pin fixtures during implementation:

- [Copilot CLI instructions](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-custom-instructions)
- [Copilot custom agents and tool aliases](https://docs.github.com/en/copilot/reference/custom-agents-configuration)
- [Claude Code project instructions](https://code.claude.com/docs/en/memory)
- [Claude Code subagents](https://code.claude.com/docs/en/sub-agents)
- [Claude Code tool reference](https://code.claude.com/docs/en/tools-reference)
- [mise installation and verification](https://mise.jdx.dev/installing-mise.html)
- [mise backends](https://mise.jdx.dev/dev-tools/backends/)
- [mise lockfiles](https://mise.jdx.dev/dev-tools/mise-lock.html)
- [CodeGraph MCP server](https://colbymchenry.github.io/codegraph/reference/mcp-server/)
- [CodeGraph CLI](https://colbymchenry.github.io/codegraph/reference/cli/)

## 15. Increment 1 contract (implemented 2026-11-08)

### Manifest schema and resolution

The initial loader supports only project instructions and agents. It uses
`go.yaml.in/yaml/v3` v3.0.5 and accepts exactly one YAML mapping document with
required string `version: "0.1"`. A numeric `0.1` is invalid. At least one project
instruction or agent resource is required; an empty agents map alone is invalid.

| Field | Contract |
| --- | --- |
| `instructions` | Optional singleton mapping with required `source` |
| `agents` | Optional map keyed by stable resource IDs |
| `agents.<id>.description` | Required nonblank string |
| `agents.<id>.instructions` | Required Markdown instruction source path |
| `agents.<id>.name` | Optional native name, defaults to the resource ID |
| `agents.<id>.capabilities` | Optional list of `files.read`, `files.find`, `files.search` |
| `agents.<id>.clients` | Optional map keyed only by `copilot-cli` and `claude-code` |
| `agents.<id>.clients.<client>.capabilities` | Optional replacement capability list |
| `agents.<id>.clients.<client>.model` | Optional nonblank string |
| `agents.<id>.clients.<client>.effort` | Optional nonblank string |

IDs and native names must match `[a-z][a-z0-9]*(?:-[a-z0-9]+)*` and contain at most
64 ASCII characters. Duplicate effective native names are errors. IDs retain
ownership identity independently of names. Description and settings strings are
preserved verbatim after a nonblank check. Source paths are normalized as below.

Absent capabilities remain nil; explicit `[]` remains a non-nil empty slice.
Client capabilities replace rather than append to shared capabilities; omission
keeps the shared value. Model and effort are exclusively client-specific:
direct agent-level fields are rejected with relocation guidance. Missing settings
resolve to nil pointers and inherit from the selected client/session. Another
client's settings never supply defaults. Model/effort strings are structurally
validated, not checked against accounts, models, or client releases yet. A future
compiler must honor or reject explicit requirements before any native mutation.

Unknown fields at every object level, unsupported format versions, duplicate
mapping keys, incorrect scalar/container types, non-string keys, explicit nulls,
anchors, aliases, merge keys, and custom tags are errors. Null is never a reset
or an alias for omission. Unimplemented declarations, including skills, MCP,
provisioning, automations, scoped instructions, and `nativeTools`, are rejected
even when empty. Both clients' settings are validated during loading, including
the unselected client's settings. YAML diagnostics include the manifest path,
field path, and available line/column; source failures include the field and path.

`manifest.FileLoader.Load` takes an explicit repository root and an optional
manifest path, and returns no partial manifest on error. `manifest.Manifest`
contains validated declarations, loaded sources, and all client-specific settings.
`Manifest.Resolve`
requires a known client and returns an independent `spec.Setup`, including copies
of source bytes, capability lists, and optional setting values. Raw manifest
bytes and normalized source paths/bytes are retained for future stale-input
binding. Loading itself does not require or remember a client choice.

### Discovery, sources, and containment

The supplied repository root is authoritative: no Git process or ancestor search
runs. With no explicit path, the only candidate is `openlune/manifest.yaml`.
`openlune.yaml` is not a fallback. Custom manifests must be repository-relative;
source paths are relative to and confined beneath the selected manifest directory,
not merely the repository root. Source files need no particular filename suffix.

Reject absolute paths, any `..` component (even if cleaning would remain inside),
backslashes, colon/drive syntax, initial tilde syntax, NUL bytes, and paths cleaning
to `.`. Normalize `.` components and repeated separators using slash paths.
Use `os.Root` for repository and pinned manifest-directory access: containment
must apply during opens, not only an earlier string or symlink check. Relative
symlinks within the relevant root are allowed; absolute links, escapes, dangling
links, and loops are rejected. The manifest file itself cannot be a symlink.
A manifest-directory symlink is permitted only when it remains inside the supplied
repository root; its opened directory becomes the source boundary.

Accept only regular UTF-8 files with nonblank text and no NUL bytes. A UTF-8 BOM
is preserved but does not make an otherwise blank source nonblank. For agent
instructions, the first nonblank line after an optional BOM cannot be `---`;
that delimiter is reserved for configuration frontmatter, which must move into
the manifest. This is an agent-specific validation rule, not a general Markdown
metadata policy. Project instruction files do not have this delimiter restriction:
their frontmatter-shaped text is preserved verbatim, without parsing, validating,
or applying metadata. This does not promise portable native frontmatter semantics.
Skills remain unsupported; their metadata contract is still open and must not
inherit the agent rule automatically.

`spec.Setup` is resolved in-memory configuration, not a YAML or Markdown format.
It combines manifest declarations with loaded instruction bodies and the selected
client's settings. A `spec.Source` represents the contents of a referenced
instruction file; an agent Markdown source is the prompt body, not a complete
agent definition or native frontmatter profile.

Accepted content is preserved byte-for-byte. Markdown references, includes,
commands, templates, environment substitutions, and URLs are never evaluated.

Containment constrains path traversal; it is not a sandbox against hard links,
mounts, or an administrator moving directories. Loading is not an atomic snapshot
of all repository inputs; increment 2 must bind and revalidate observed inputs.
This implementation is tested on macOS arm64. Other hosts and client execution
contexts are not runtime-qualified by the offline fixtures.

### Contributor selection state

`selection.Resolver` is an internal boundary with an injected selection store and
optional interactive prompt callback. Precedence is explicit client, saved choice,
then prompt. A missing prompt means noninteractive operation and requires
`--client copilot-cli` or `--client claude-code` when no saved choice exists.
No installed-client detection, default selection, or client execution occurs.
Successful explicit/interactive choices must be persisted; persistence errors and
prompt cancellation are returned. Saved choices are reused without writes.

`state.FileSelectionStore` uses only `.openlune/selection.json`:

```json
{"version":1,"client":"copilot-cli"}
```

Require exactly the integer version and known string client fields, rejecting
unknown/duplicate keys, malformed JSON, missing fields, and trailing values.
Missing state means no choice; malformed state is an error. A valid explicit
selection bypasses reading the saved choice and may replace corrupt selection
JSON, but cannot bypass unsafe filesystem paths. It never grants ownership.

New state directories/files use 0700/0600 permissions. Existing directory
permissions are preserved. Symlinked state directories/files and non-regular
state files are rejected. Files are published by syncing a private temporary
file and atomically renaming it in the pinned local state directory. Equivalent
valid saved choices are not rewritten. Concurrent publications use the last
successful rename; a detected replacement during an observed read may fail and
require retry. This is contributor preference storage, not apply locking or a
configuration recovery journal; no power-loss durability guarantee is made.

The resolver/store are not wired into `plan`, `apply`, or `verify` until those
workflows exist. Those commands remain unsupported without state/configuration
writes, as do both adapter compilers. No new CLI command is introduced.

### Offline evidence and the next boundary

`examples/offline` contains a complete default manifest, project instructions,
reviewer instructions, an instructions-only variant, and client-setting examples.
It can be loaded/resolved through the internal API without installed clients or
network access; it is not an executable plan/apply example yet.

`internal/adapter/testdata/compatibility` records reference fixtures attributed to
[Copilot CLI 1.0.107](https://github.com/github/copilot-cli/releases/tag/v1.0.107)
and [Claude Code 2.1.318](https://github.com/anthropics/claude-code/releases/tag/v2.1.318),
reviewed on 2026-11-08 against their linked official documentation. Each records
an intended project-local context, candidate tool mappings, inheritance and empty
list examples, and limitations. They are documentation-backed, structurally
checked offline, and runtime-unqualified. Live documentation may describe newer
behavior than the attributed release. No client binary/model call was used to
qualify them, and no qualified adapter support is advertised.

Increment 2 must qualify both renderers and the instructions/reviewer → plan →
confirmed apply → verify → no-change plan slice, with ownership, containment,
locking, stale-input checks, and recovery. Provisioning follows that working
configuration slice; initialization follows provisioning.
