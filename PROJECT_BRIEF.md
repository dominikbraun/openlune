# OpenLune — product and design brief

Status: design decisions and proposals from the manifest-design discussion, summarized 2026-11-06, refined through increment 1 on 2026-11-08, increment 2 on 2026-11-09, and an agreed operational simplification on 2026-11-11. The increment 2 runtime-qualification gate remains open; see section 16. These are intended product interfaces, not a claim that the commands or integrations are implemented.

This document replaces the earlier proposed v0.1 implementation contract. The discussion deliberately expanded the product beyond its instructions-only, Copilot-only configuration slice. Distinguish decisions below from proposals and unresolved details; do not silently turn an example into a tested compatibility guarantee.

## 1. Product direction

The project is named OpenLune. Use `openlune` for the executable, Go package and module paths, shared manifest directory, lockfile basename, and `.openlune/` local state. Retain only the current OpenLune icon and wordmark; superseded artwork and former-name references have been removed.

Brand artwork (selected 2026-11-09): the wordmark at `assets/wordmark.svg` spells `OpenLune` in custom mixed-case geometric lettering, following the Lunar Precision / Soft Geometry direction. It uses rounded curves, a 10-unit stroke, aligned visible capital tops and baselines, and shared geometry for repeated lowercase n/e letters. The L/u spacing is optically tightened by 4 units. Its viewBox includes 12 units of clear space around the visible artwork, including the p descender.

The README uses `assets/wordmark-readme.svg`, a copy of the master wordmark with a 420-pixel intrinsic width and proportional height. Keep its geometry, gradient, and viewBox synchronized with `assets/wordmark.svg`; only the intrinsic dimensions differ.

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
.openlune/                   # Local client choice and whole-file ownership
```

Use `openlune/manifest.yaml` as the default manifest. Source paths resolve relative to the manifest. The default directory layout is a convention, not a requirement; an explicit manifest-path option should support other layouts. Native output paths resolve relative to the target repository.

Use named sections for resource types, with map keys as stable resource IDs. Avoid repeating `kind`, `spec`, and `id`. Use a format version such as `version: "0.1"`; quoting is the preferred example style, while ordinary YAML scalar conversion also accepts `version: 0.1`. It is independent of the OpenLune release version.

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

Each plan and apply uses one concrete client. Supporting multiple simultaneously applied clients and their interactions is an open design question.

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

Model and effort belong exclusively under `agents.<id>.clients.<client>`; there are no shared agent-level model or effort settings. The loader accepts nonblank strings without substituting values. Adapters validate supported settings against documented native syntax and preserve accepted values in generated configuration. Plans show the configured requests and known runtime override behavior. Effective client/model/version behavior requires separate runtime qualification, as described in section 16. Native overrides must not be accepted as arbitrary unvalidated fields. Client capability lists replace the shared list rather than implicitly append. The separately named `nativeTools` proposal intentionally adds explicit native access to the shared capability baseline.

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
6. Record the documentation or runtime evidence and known limitations for each mapping. Do not imply security enforcement from a tool allowlist.
7. Native workflow mechanisms do not all need portable equivalents. Client-injected mechanisms must be disclosed; reject contexts where they contradict an explicit restriction.

Each adapter defines an explicit capability-to-tools map, with every tool's full
capability footprint and a declared native output order. A shared pure resolver
looks up each requested capability, rejects missing mappings or unrequested
grants, and emits shared tools once in the adapter's order. It copies returned
metadata so callers cannot mutate the predefined mappings. Inheritance, explicit
empty-list policy, native tool definitions, and disclosures belong to each adapter.

Settled schema semantics: absent `capabilities` preserves inheritance from client defaults; `capabilities: []` requests no optional tools. The loader preserves that distinction and rejects unknown capabilities. Native rendering, default grants, and zero-tool behavior still require client qualification; accepting these inputs does not establish runtime support.

Candidate families discussed: `files`, `notebooks`, `code`, `shell`, `web`, `agents`, `tasks`, `execution`, `planning`, `worktrees`, `skills`, `mcp.resources`, `schedules`, `interaction`, `publishing`, and `review`. This is exploratory vocabulary, not a supported capability catalog. Promote individual capabilities only after comparing and testing implementations.

## 7. What reproducibility means

Promise to reproduce the declared setup and make local variation visible.

- Configuration reproducibility means equivalent managed configuration for the same declared inputs, selected client, adapter compatibility, and locked dependencies.
- Execution conditions can still vary by inherited model, effort, session permissions, account access, external services, and client behavior.
- Identical AI output is not promised.

Omitted model/effort settings intentionally inherit client or session defaults. Plans must identify that inheritance rather than imply a pinned model. Adapters must preserve explicit settings in native configuration or reject them, never substitute values during compilation. Native client overrides, model fallback, and effort limits are disclosed execution conditions whose effective behavior requires runtime qualification. Client independence permits intentional variation; hidden variation is the problem.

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
- Use a temporary download, verify its digest, and publish it when complete. Failed downloads can be discarded and retried; a generic cache recovery system is not required.
- Use the managed executable by absolute path rather than whichever mise is on `PATH`.
- Validation and planning do not trigger downloads.
- Offline binary loading and cross-process installation coordination are later requirements; neither blocks the first online provisioning slice.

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

Keep a local success receipt keyed by server ID and the initialization command
and installation identity. Do not infer completion from an existing directory.
Show initialization commands before execution. Failure or interruption may leave
arbitrary effects; make retries explicit and explain that the command may need
manual cleanup. Detailed receipt fields and retry flags belong to increment 4.
Do not build generic side-effect detection or rollback, or bind receipts to
filesystem inodes. Missing local state cannot prove whether a command ran before;
make that limitation visible rather than trying to solve it universally.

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

`apply` computes a fresh plan, asks for confirmation, and recomputes the plan
once before writing. If the reviewed result
changed, it stops and asks the user to run apply again. Noninteractive apply
requires `--yes`; it does not bypass ownership or compatibility conflicts.

Saved executable plans (`plan --out` / `apply --plan`) and automatic configuration
recovery (`apply --recover`) are deferred. Ordinary `plan` output is advisory;
apply always reviews the current inputs. No persisted approval or repository
inode binding is required.

For future provisioning, prefer a small, explicit sequence: validate known native
conflicts, resolve missing dependency information, review the concrete operations,
install packages, run any approved initialization, then generate configuration.
Preparation effects must be disclosed. Planning remains offline. Launching a
managed MCP server must not implicitly install packages or initialize a repository.

An explicit `openlune lock` command remains a future option for writing shared
resolution data without initialization or client configuration. Implement one
qualified backend first. Version pinning, download integrity, command/argument
execution without an implicit shell, and no silent initialization rerun remain
important boundaries. Lock serialization, installation reuse, and initialization
receipts are decisions for those increments, not reasons to build a generic
transaction engine now.

Installation and initialization can leave partial effects. Report the failed
operation and completed work; do not promise rollback of packages or arbitrary
commands. Design retry behavior around the specific backend and initializer.

## 12. Proportionate safety and implementation foundations

Agreed simplification (2026-11-11): prioritize useful feature breadth and readable
code over broad operational guarantees. This supersedes earlier requirements for
executable saved plans, durable configuration journals, automatic rollback,
publication evidence, apply locking, repository/lock inode binding, and exhaustive
race or power-loss handling. Keep ordinary ownership and path checks and atomic
replacement of each file. A multi-file apply is not a transaction.
Concurrent applies or editors, abrupt termination, power loss, and partial application can
require manual repair. Do not add infrastructure for these cases without a
concrete product need.

- Preserve unmanaged native configuration and detect local edits to owned artifacts.
- Never infer ownership from matching bytes, silently adopt existing files, or automatically delete removed resources.
- Centralize native writes with repository-relative path checks, ownership/edit detection, and a pre-write plan comparison.
- Preserve unrelated entries in shared JSON documents.
- Keep planning logic pure and separate from provisioning and filesystem execution.
- Use official client documentation and version-attributed fixtures; do not invent native fields or promise capabilities from documentation alone.
- Test in temporary repositories and fake home directories, never contributors' real agent configuration.
- Keep an offline instructions-only example even though the main README showcases provisioning.
- Report unimplemented commands honestly.

Existing native configuration is protected even when its bytes match generated output. Initially, an unowned destination blocks apply with the exact conflicting path or JSON entry. Do not add an implicit adoption, merge, or overwrite mode. Users can review and explicitly relocate/remove their own conflicting configuration before replanning, or use a clean checkout. Generated files committed to Git will likewise be unowned on a fresh clone. Document that limitation and recommend committing manifest/source/lock inputs rather than generated outputs until an explicit adoption design is implemented. State loss must not trigger automatic takeover.

The repository is initialized as the root Go module `github.com/dominikbraun/openlune`, requiring Go 1.27.3. The initial scaffold provided CLI routing, the delegating application service, adapter registration, and in-memory contracts. Strict manifest loading and local selection persistence were implemented in increment 1. Increment 2 now implements documentation-backed native rendering and the guarded configuration workflow described in section 16. Provisioning and initialization remain unimplemented. Keep client adapters, capability mapping, mise integration, initialization, and file application as focused internal responsibilities. Centralize native writes without requiring a general transaction or recovery framework.

Agreed architecture foundation:

- An `OpenLune` application service exposes command operations such as plan, apply, and verify, delegating to specialized services. A separate CLI package handles arguments, presentation, and confirmation; the entry point wires dependencies.
- Client-independent specs are distinct from manifest loading and validation. A `client` package defines client identities; an `adapter` package defines the integration contract, with concrete integrations in separate implementation packages.
- Adapters compile resolved specs into desired native artifacts and structured disclosures, including exact capability mappings, granted tools, inherited settings, and compatibility limits. Compilation is deterministic and performs no filesystem writes, downloads, or process execution.
- Each concrete client adapter owns native file formats and frontmatter, output paths, capability mappings, setting validation, discovery locations, compatibility disclosures, and its adapter revision. It implements these decisions through the adapter interface. Shared helpers may provide pure encoding or data operations and must remain free of client identities and native policy. Adding an adapter extends registration and the supported-client catalog without adding client branches to shared rendering or workflow code.
- Native file layouts use fixed, embedded templates within each client adapter package. Adapters populate typed native data after validation and capability mapping; templates handle layout and safely encode metadata without evaluating source instruction text. Project instructions pass through byte-for-byte while no native wrapper is required. Agent templates are part of increment 2; skill templates follow the skill metadata contract in increment 5. These are implementation templates, not user-configurable templates or a shared format with client branches.
- Adapters return desired configuration rather than writing native files. Planning compares that configuration with observed targets and ownership; verification inspects managed state; application executes reviewed operations through the centralized guarded writer. Adapter compilation does not itself establish ownership or authorize mutation.
- Compilation may be composed from finer-grained agent, skill, instruction, and capability-mapping components. Whether capability mapping is a separate adapter-interface method remains open; compilation must report its mapping so planning can display the actual grants. This architecture does not finalize skill specs or expand qualified resource support.
- Implementation packages start under `internal/`; a public Go API is not required for the CLI foundation. `cmd/openlune` wires the application service and command services. The adapter contract is `Definition() Definition`, `Compile(spec.Setup) (Compilation, error)`, and `AllowsNativePath(string) bool`. Definitions declare repository-relative instruction discovery locations. Planning uses these declarations for overlap detection and validates output paths against the selected adapter. The writer checks paths and observed file contents before replacing files. The registry requires explicit, unique integration identities and never chooses a default. Both concrete integrations still advertise no runtime-qualified resources or client contexts. Their current rendering is documentation-backed and discloses this limitation.
- Specs and artifacts are in-memory Go contracts, not a manifest or persistence schema. The initial shapes represent instructions, agents, and desired whole files; shared-document edits require a separate structured representation before support is added. Omitted capability lists and model/effort settings remain distinguishable from explicit values without implementing unqualified client behavior. Skill, MCP, and provisioning specs remain deferred to their design and qualification boundaries.
- The CLI accepts plan/apply/verify with `--manifest` and `--client`, plus `apply --yes` for noninteractive confirmation. It uses the working directory supplied by the entry point as the target root; ancestor repository discovery is not implemented. The CLI persists selection for plan/apply, while verify only reads it. The workflow performs no client execution, provisioning, or initialization.

The internal `cli.Run` entry point takes context, arguments, repository root,
and application explicitly. Its `Options` groups `Input`, `Output`, `ErrorOutput`,
and `Interactive` as the caller's communication settings.

The original M0–M4 schedule, mandatory saved-plan workflow, native-only agent profiles, single fixed client, and prohibition on provisioning during apply are superseded. AGENTS.md now links to this brief. The root openlune.yaml is an illustrative template for the new layout, not a complete runnable fixture with source files.

## 13. Implementation sequence and acceptance gates

These increments describe feature slices, not a requirement to finish every operational edge case before moving on. Later product questions do not block earlier slices. Skills may move forward once their small metadata contract is agreed, independently of provisioning hardening.

| Increment | Deliverable | Required evidence |
| --- | --- | --- |
| 1. Contract and fixtures | Strict schema for the first slice, complete offline source fixture, local client selection, recorded Copilot CLI and Claude Code reference fixtures | Unknown fields/versions, duplicate keys, unsafe paths, and invalid declarations fail; no client configuration or external execution during validation |
| 2. Portable configuration slice | Instructions and reviewer rendering for both clients; plan/apply/verify with ownership and per-file atomic writes | Create → verify → no-change plan for both clients; explicit file capability mappings and inherited settings visible; incompatible mappings rejected |
| 3. Provisioning slice | Verified on-demand mise acquisition, minimal lock data, one qualified CodeGraph installation backend, managed launch environment | One fresh installation and repeat apply; corrupt downloads rejected; selected runtime used; launch never installs implicitly |
| 4. Initialization slice | Initialization receipts, explicit retry behavior, sequential apply orchestration | Failed/interrupted initialization prevents new configuration publication; successful unchanged initialization never repeats; ambiguous retries require resolution |
| 5. Broaden qualified support | Skills, additional capability mappings and package backends, then other explicitly designed features | Each feature has focused behavior tests and honest documentation of client/runtime evidence |

The initial supported resource subset must reject unimplemented declarations honestly. Do not silently accept the full README example before provisioning and initialization exist. Keep that example as the intended product workflow and provide a separate runnable offline fixture from the first increment.

Cross-cutting acceptance criteria:

- Unmanaged collisions and local edits block replacement, including identical unowned bytes.
- Removed resources retain their artifacts and ownership records; no automatic deletion.
- Unchanged inputs produce no native rewrites, package reinstalls, or initialization reruns.
- Confirmation refusal and detected changes during review stop before native writes.
- Configuration files are replaced individually; failures can leave partial application and require manual repair. Tests cover that limitation rather than automatic rollback.
- Future downloads verify integrity before use. Backend-specific installation and retry behavior needs focused tests, without an exhaustive crash-consistency framework.
- Temporary repositories and fake homes isolate tests from contributor settings. Network/client checks are explicit integration work; ordinary tests need no paid model calls.
- Record actual runtime evidence before claiming runtime-qualified support. Do not make exhaustive platform qualification a prerequisite for broader implementation.

## 14. Decisions needed at each implementation boundary

Increment 1 decisions and evidence are recorded in section 15. Compatibility fixtures are version-attributed offline references, not runtime qualification. Before advertising runtime-qualified client support, exercise the generated instructions and reviewer in the actual clients and record versions and context. Documentation-backed rendering can ship with its limitations stated. Unsupported requests may remain rejected; an exhaustive host/context/tool matrix is not an increment 2 prerequisite.

Before provisioning, settle the smallest mise/backend/lock/launcher contract needed for one working installation. Before initialization, settle successful receipt recording and explicit retries after failure. Avoid speculative machinery for additional backends and generic recovery.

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

The loader supports only project instructions and agents. As simplified on
2026-11-11, it decodes typed declarations with `go.yaml.in/yaml/v3` v3.0.5 and
`KnownFields(true)`. Exactly one YAML document and format version `0.1` are
required. The library's scalar conversion accepts quoted or unquoted `0.1`.
At least one instruction or agent is required; an empty agents map alone is invalid.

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
direct agent-level fields are unknown fields and are rejected by the YAML decoder. Missing settings
resolve to nil pointers and inherit from the selected client/session. Another
client's settings never supply defaults. Model/effort strings are structurally
validated by the loader, without checking accounts, models, or client releases.
Adapters preserve supported explicit settings in native configuration or reject
unsupported values before any native mutation. Section 16 records current rendering.

Unknown fields and duplicate mapping keys are rejected by the YAML decoder.
Unsupported versions, blank required values, invalid resource/native names,
unsafe paths, duplicate native names, and unsupported or duplicate capabilities
are checked after decoding. Unimplemented declarations, including skills, MCP,
provisioning, automations, scoped instructions, and `nativeTools`, remain unknown
fields even when empty. Both clients' settings are validated during loading.

Ordinary YAML behavior replaces custom syntax restrictions: anchors, aliases,
merge keys, and scalar tags are handled by the library; scalar values may be
converted to strings. Null optional fields behave like omission, including
`capabilities: null`; explicit `capabilities: []` remains distinct and requests
no optional tools. A null required field fails the corresponding nonblank check.
No custom tags or source contents are executed. A mistyped optional null can
therefore inherit defaults; users wanting no optional tools must use `[]` (which
current adapters reject until supported), not null.

Decode diagnostics include the manifest path and the library's available line
and field/type information. Product validation errors identify the semantic field;
source errors also identify the path. Detailed custom YAML columns and full
nested paths for decode errors are no longer promised.

`manifest.FileLoader.Load` takes an explicit repository root and an optional
manifest path, and returns no partial manifest on error. `manifest.Manifest`
contains validated declarations, loaded sources, and all client-specific settings.
`Manifest.Resolve`
requires a known client and returns an independent `spec.Setup`, including copies
of source bytes, capability lists, and optional setting values. Normalized source paths and source bytes are retained for compilation; raw
manifest bytes do not participate in approval or persistence. Loading itself does not require or remember a client choice.

### Discovery, sources, and containment

The supplied repository root is authoritative: no Git process or ancestor search
runs. With no explicit path, the only candidate is `openlune/manifest.yaml`.
`openlune.yaml` is not a fallback. Custom manifests must be repository-relative;
source paths are relative to and confined beneath the selected manifest directory,
not merely the repository root. Source files need no particular filename suffix.

Reject absolute paths, any `..` component (even if cleaning would remain inside),
backslashes, colon/drive syntax, initial tilde syntax, NUL bytes, and paths cleaning
to `.`. Normalize `.` components and repeated separators using slash paths.
Use `os.Root` for repository and manifest-directory access to confine file opens. Relative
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
of all repository inputs; apply recomputes its plan once after confirmation.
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

Require version 1 and a known client. Missing state means no choice; malformed
or unsupported state is an error. An explicit selection may replace malformed
JSON but cannot bypass unsafe paths or confer native-file ownership. Local JSON
uses the standard decoder with unknown-field and trailing-value checks; it is
not an executable review format.

Selection reuses the same small repository file writer as configuration. New
state directories/files use 0700/0600; unchanged valid choices are not rewritten.
Symlinks and non-regular files are rejected. Concurrent choice writes can fail
and be retried. No directory/inode replacement or power-loss guarantee is made.

At the increment 1 boundary, the resolver/store were not wired into workflow
commands and the commands/compilers returned unsupported errors. Section 16
records their subsequent implementation. No validation command was introduced.

### Offline evidence and the next boundary

`examples/offline` contains a complete default manifest, project instructions,
reviewer instructions, an instructions-only variant, and client-setting examples.
It can be loaded/resolved through the internal API without installed clients or
network access. At the increment 1 boundary it was not executable; section 16
now records the offline plan/apply workflow and its qualification limitations.

`internal/adapter/testdata/compatibility` records reference fixtures attributed to
[Copilot CLI 1.0.107](https://github.com/github/copilot-cli/releases/tag/v1.0.107)
and [Claude Code 2.1.318](https://github.com/anthropics/claude-code/releases/tag/v2.1.318),
reviewed on 2026-11-08 against their linked official documentation. Each records
an intended project-local context, candidate tool mappings, inheritance and empty
list examples, and limitations. They are documentation-backed, structurally
checked offline, and runtime-unqualified. Live documentation may describe newer
behavior than the attributed release. No client binary/model call was used to
qualify them, and no qualified adapter support is advertised.

Increment 2 exercises both renderers and the instructions/reviewer → plan →
confirmed apply → verify → no-change plan slice, with ownership, path checks,
a basic lock, and a fresh-plan comparison after confirmation. Provisioning follows that working
configuration slice; initialization follows provisioning.


## 16. Increment 2 configuration implementation (simplified 2026-11-11)

### Scope

Both adapters render project instructions and native agent profiles with
deterministic ordering and byte-preserving prompt bodies. Copilot writes
`.github/copilot-instructions.md` and `.github/agents/<name>.agent.md`; Claude
writes `CLAUDE.md` and `.claude/agents/<name>.md`. Embedded templates lay out
profiles; metadata is safely quoted. Shared JSON document edits, skills, MCP
provisioning, and initialization remain unimplemented.

Claude renders explicit native model identifiers and effort (`low`, `medium`,
`high`, `xhigh`, `max`), preserving values and omission. Copilot rejects explicit
model/effort. Omitted capabilities inherit defaults; explicit empty capabilities
are rejected. Copilot's combined search tool requires both `files.find` and
`files.search`; Claude maps read/find/search separately. These are native tool
mappings, not a sandbox or universal permission policy.

Rendering remains documentation-backed and runtime-unqualified. No exact-version
client/model session has established discovery or effective tools/settings.
`verify` checks managed file consistency, not actual client behavior. Real client
smoke checks are the next evidence priority; an exhaustive qualification matrix
is not required before proceeding with other feature work.

### Workflow and ownership

```sh
openlune plan --client claude-code
openlune apply --yes
openlune verify
openlune plan                         # No configuration changes
```

Use separate clean repositories for each client. Plan/apply save explicit or
interactive client choices; verify only reads selection. Interactive apply shows
the current plan and asks for confirmation; noninteractive apply requires `--yes`.
Refusal or EOF does not publish native files. Selection may have been saved.
Plans show native content changes, tool mappings, inherited/configured settings,
retained resources, and known limitations. Preview text escapes terminal controls;
generated files retain the original source bytes.

Apply computes the plan again after confirmation. A changed result requires
another apply. No process lock is acquired or created. Run one apply at a time
per checkout; concurrent applies can conflict or leave inconsistent configuration
and ownership requiring manual repair. Per-file checks may catch conflicts but
do not serialize writers. Existing lock files from earlier development versions
are ignored. Removing the platform-specific lock does not establish runtime
qualification on additional hosts. No persisted executable plans, automatic
recovery command, or transaction journal are produced.

`.openlune/ownership.json` version 1 records the client and each whole-file resource
identity, path, and content hash. Permission bits are not ownership metadata or
configuration drift. Older permission fields are ignored by normal JSON decoding. Unowned files (even identical
ones), changed/missing owned files, renamed IDs at owned paths, malformed state,
and different-client ownership block application. Removed resources and their
ownership remain. Unchanged apply rewrites neither native files nor ownership.
Known instruction overlap between registered clients is diagnosed; comprehensive
client discovery isolation is not promised. Commit manifest/source inputs rather
than generated outputs: a fresh clone cannot adopt those outputs automatically.

The file writer uses repository-relative paths through `os.Root`, rejects existing
symlink components and non-regular destinations, checks the observed target, and
publishes a sibling temporary file atomically. New private state is 0700/0600;
new native files are 0644 and updates preserve the destination
permissions observed by the writer. A chmod does not invalidate planning,
verification, or review. Temporary
files are cleaned on ordinary errors but can remain after abrupt termination.
No filesystem sync or power-loss durability guarantee is made. Path checks do
not defend against hostile concurrent directory replacement, hard links, or mounts.

### Accepted failure behavior

Native files are written sequentially and ownership is published last. Apply is
not atomic across files. A failure or interruption can leave some files changed
with old or missing ownership. The error reports completed writes where possible;
there is no automatic rollback, retry, adoption, or repair. Later ownership and
collision checks usually stop further changes, but there is no durable completion
log after process death.

To repair, inspect the outputs against the manifest and previous configuration.
Restore modified owned files to their previous content, or relocate newly
created unowned outputs, then replan. Preserve any user edits. Do not delete
ownership state to bypass conflicts. Backups and version control are the user's
responsibility. Legacy `transaction.json` files from the earlier implementation
block application with a manual-resolution diagnostic; they are never replayed.

### Evidence

Focused offline tests cover both clients' create → verify → no-change flow,
updates, settings/mappings, confirmation, changes during review, ownership and
unmanaged collisions, retained resources, path rejection,
permission changes without drift, typed YAML decoding and ordinary YAML syntax,
and partial-write failure with manual repair. No fault-injection checkpoints,
inode publication evidence, saved-plan tampering tests, or rollback machinery
remain. Client runtime qualification and all provisioning/initialization work
remain outstanding.
