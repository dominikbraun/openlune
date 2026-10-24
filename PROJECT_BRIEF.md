# Apolune — Codex project briefing

Status: proposed v0.1 implementation contract. Prepared 2026-10-24.

## 1. Purpose and provenance

Apolune is a free and open-source CLI for **Agent Infrastructure as Code**: declare an AI development setup in a repository, inspect drift, and safely reproduce its configuration. A teammate should be able to review the declaration and recreate the intended setup without copying hidden personal configuration or following an installation wiki.

The first product is a small configuration reconciler for GitHub Copilot CLI. It configures instructions, custom agents, skills, and existing MCP server launch definitions. It does not run coding agents or manage MCP server processes.

The reference conversation is “Research FOSS Agent Ideas,” ID `6ad9c06c-00a4-83ed-9bd0-7645f8435a13`. Retrieval exposed recent user questions about mise, npx, and scope, but assistant answers were unresolved content references and older discussion was unavailable. Explicit decisions below come from the current request. Language, file layout, command syntax, schema, and staging are recommendations made here, not recovered historical decisions. All `apolune` commands and manifest fields in this document are **proposed Apolune interfaces**, not existing platform APIs.

## 2. Decisions and positioning

| Decision | Consequence |
| --- | --- |
| Copilot-first | Ship one working adapter before adding another provider. Proposed first surface: Copilot CLI; VS Code and cloud agent are separate future adapters/capabilities. |
| Reproducibility over portability | Preserve native provider meaning. Reject unsupported features instead of silently translating them into weaker equivalents. |
| FOSS | Public source, locally usable without an Apolune account or hosted control plane. Recommend Apache-2.0; confirm the license choice before publishing. |
| Conservative and non-destructive | Preview changes, track ownership, stop on conflicts, preserve unmanaged configuration. No automatic deletion in v0.1. |
| No MCP runtime manager initially | Register existing commands and diagnose prerequisites. No install/update/start/stop/supervise service lifecycle. |
| Avoid a Terraform clone | No HCL, provider marketplace, remote state backend, general expression language, cloud resource graph, or destroy workflow. |
| dotsagents is competition | Treat it as a named competitive reference. Validate its actual repository and current capabilities before making comparisons; no authoritative project identity was established during this research. |
| Desktop-native scheduled tasks deferred | Do not inspect or write desktop databases, private APIs, or undocumented task stores. No schedule resource in v0.1. |

Differentiation hypothesis to validate against dotsagents and adjacent dotfile tools: safe desired-versus-observed reconciliation, explicit configuration ownership, import without takeover, and repeatable verification for a specific agent development surface. Do not claim feature superiority without evidence.

## 3. MVP boundary

One developer, one trusted Git repository, one manifest, one Copilot CLI adapter, repository scope only. Initial write support and CI qualification: macOS and Linux. Recognize unsupported hosts before any mutation; Windows write support follows filesystem safety qualification.

Ship:

- Local YAML manifest with strict versioned validation.
- Repository-wide instructions, whole custom-agent profile files, skill directories, and local stdio MCP configuration entries.
- Deterministic preview, guarded apply, read-only drift verification, and local ownership records.
- Read-only import of supported repository configuration into a reviewable candidate manifest and source tree.
- Diagnostics for Copilot and MCP executable prerequisites; optional bounded MCP connection probe.
- A complete offline example and tests using temporary repositories and fake home directories.

Non-goals: user/global configuration writes, remote Git/registry resource fetching, automatic dependency installation, MCP hosting, remote HTTP/SSE MCP in the first release, OAuth/secret management, agent execution/orchestration, chat migration, model provisioning, hooks/arbitrary setup scripts, GUI, cloud services, automatic prune/destroy, scheduled tasks, comprehensive cross-provider portability, or infrastructure provisioning. Do not add empty abstractions for these features.

Success means a second machine with the documented prerequisites produces equivalent managed configuration for the same inputs. It does **not** mean identical model output, credential state, transitive package resolution, or external service behavior.

## 4. First repository and implementation choices

Recommend Go for a small distributable CLI that does not require Node or Python to run. This is an implementation proposal; do not introduce another runtime solely for the CLI. Pin the compiler and module dependencies when scaffolding, commit `go.sum`, and use maintained parsers. Do not guess a current compiler or SDK release in generated setup files.

Suggested layout:

```text
cmd/apolune/                 CLI parsing and exit/report handling
internal/manifest/          strict loader, normalized model, validation
internal/provider/copilot/  native discovery, parsing, rendering, fixtures
internal/reconcile/         pure diff and ownership rules
internal/fsapply/           path checks, lock, journal, atomic replacement
internal/state/             ownership and transaction records
internal/importer/          candidate export; never takes ownership
internal/verify/            diagnostics and optional MCP probe
schema/apolune-v1alpha1.json
examples/minimal/           supplied apolune.yaml and agent-infra/ tree
testdata/copilot/           version-attributed native configuration fixtures
docs/compatibility.md       tested versions, official evidence, limitations
AGENTS.md
PROJECT_BRIEF.md
LICENSE
```

Use one binary and ordinary internal packages. No dynamic provider loading, daemon, SQL database, or separate package-manager framework. Keep the planner pure and filesystem mutation concentrated in one executor.

Copy the supplied `AGENTS.md` and this brief to the new project root. Put `apolune.yaml` and `agent-infra/` together under `examples/minimal/`. The example is input for the CLI to be built; it does not imply Apolune is already available.

## 5. Manifest contract

`apolune.yaml` declares desired configuration. Sources are committed native files, not a new prompt language. See the supplied manifest for a complete offline example with three resources and no MCP prerequisites.

Top-level shape:

```yaml
apiVersion: apolune.dev/v1alpha1
kind: AgentEnvironment
metadata:
  name: example
target:
  provider: copilot-cli
  scope: repository
resources: []
```

The API version is a proposed identifier, not a claim that a domain or schema endpoint is registered. Do not publish a `$schema` URL until it exists.

Common resource fields: `id`, `kind`, `spec`. IDs match `[a-z][a-z0-9-]{0,62}` and are unique across the manifest. Names in native files and IDs are deliberately separate: renaming an ID must not silently adopt an existing artifact. Top-level `metadata.name` is an environment identifier with the same syntax. One environment per repository in v0.1; a different name colliding with existing ownership is an error.

| Resource `kind` | Required `spec` fields | Native target |
| --- | --- | --- |
| `instructions` | `source`: relative UTF-8 Markdown file | `.github/copilot-instructions.md`; at most one resource |
| `agent` | `name`: safe slug; `source`: Markdown profile file | `.github/agents/<name>.agent.md` |
| `skill` | `name`: safe slug; `source`: directory containing `SKILL.md` | `.github/skills/<name>/` |
| `mcpServer` | `name`: safe slug; `transport: stdio`; `command`: executable; `args`: string array; `tools`: nonempty string array | One named entry in `.github/mcp.json` under `mcpServers` |

Resource-specific optional fields: none initially. `command` is either a bare executable name resolved through the launch environment or a repository-relative executable path beginning `./`. Reject absolute paths and shell command strings in portable input. `args` is passed as an argument vector, never joined into a shell command. Arguments may contain provider-supported values, but local file paths within them require validation and documented launch semantics; Apolune cannot infer arbitrary argument meaning.

Generate JSON Schema with `additionalProperties: false` at every Apolune-owned object level, tagged `oneOf` resource variants, exact enums, required fields, and matching slug constraints. Add semantic validation for uniqueness, target collisions, containment, native frontmatter, and runtime prerequisites; JSON Schema alone is insufficient. Reject duplicate YAML keys, multiple YAML documents, custom tags, and excessive alias expansion. No templating, interpolation, implicit environment expansion, includes, arbitrary destinations, or shell evaluation.

Source paths are relative to the manifest directory and must stay inside both it and the repository root. Reject symlinks in source trees or destination ancestors, traversal, device/FIFO/socket files, and case-folded target collisions. Copy ordinary skill files, including dotfiles; require explicit bounded size/file-count limits (initial defaults: 1 MiB per file, 10 MiB per resource, 1,000 files per skill). Preserve executable bits for reviewed skill scripts. Never execute source content during load, plan, import, or default verification.

Agent and skill content stays native. Validate required native metadata against the selected adapter compatibility fixtures. Do not rewrite prompt bodies or silently normalize tool permissions. For skills require the declared name to match `spec.name`. Surface unsupported native fields; preserve fields with documented meaning rather than inventing equivalents.

### MCP declaration example, separate from the minimal starter

```yaml
- id: project-tools
  kind: mcpServer
  spec:
    name: project-tools
    transport: stdio
    command: project-mcp
    args: []
    tools: [read_project]
```

`project-mcp` and `read_project` are schematic, user-supplied names. This fragment is not a downloadable package or a runnable server. Before using it, replace them with an installed, versioned executable and its actual advertised tool names. Prefer explicit tool names; `['*']` is allowed only when deliberately declared and must be visible in the plan.

For this resource the Copilot adapter renders a native entry with `type: local`, `command`, `args`, `tools`, and an empty `env` object. Apolune's `stdio` value is internal schema vocabulary; it is not copied blindly into every provider.

Secrets are outside the MVP manifest. Do not import literal environment/header credentials, resolve secrets into generated tracked files, or invent `${...}` substitution syntax. Reject native resources requiring unsupported credential mapping and report the limitation without printing values. Adding environment or credential references requires a documented and fixture-tested provider capability first.

## 6. Copilot adapter: evidence and limits

Current GitHub documentation supports repository custom instructions in `.github/copilot-instructions.md`, custom agents under `.github/agents`, and skills under `.github/skills`. Keep their semantics distinct. Sources: [instructions](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-custom-instructions), [agents](https://docs.github.com/en/copilot/how-tos/copilot-cli/use-copilot-cli/invoke-custom-agents), [skills](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills).

GitHub documents `.github/mcp.json` as a shared repository configuration location and `mcpServers` as a supported container. `.mcp.json` and nearer working-directory definitions can override it. Diagnose shadowing rather than modifying higher-precedence files. User settings normally live under `~/.copilot`, subject to `COPILOT_HOME`; they are outside v0.1 write scope. [MCP configuration and precedence](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-mcp-servers).

These are file-based integrations, not a promised management API. Do not invent Copilot REST endpoints, generic agent import APIs, SDK operations, or desktop automation APIs. Recheck official documentation while implementing and record the exact tested CLI version and fixture provenance in `docs/compatibility.md`. Documentation is evidence; conformance tests against a selected version determine the compatibility claim.

Adapter operations are internal Go contracts, not vendor APIs:

```text
Capabilities(target, detectedVersion) -> supported features + evidence
Discover(repo, scope) -> native documents, observations, diagnostics
Render(resource, context) -> desired whole files or named JSON entries
Import(observations) -> candidate sources/resources + limitations
Verify(observations, desired) -> structured findings
```

Adapters never write directly. The reconciler receives ownership units, current representations, desired representations, and diagnostics. MCP ownership unit is a server key; file resources own a whole file; a skill owns its directory and tracked file inventory. Planner and executor do not need provider-specific branches.

Preserve unrecognized top-level JSON keys and unmanaged server entries semantically. If parsing fails, duplicate JSON keys are present, or the document is an unsupported format, block mutation. The adapter emits regular JSON; whitespace can change when a shared JSON document is rewritten, and the plan must disclose this. Do not silently convert an unfamiliar bare-map variant; support it with fixtures or reject it.

## 7. Commands and workflow

All commands below are interfaces to implement. `--file` defaults to `apolune.yaml`; the manifest directory must be inside a Git repository, whose root is the target root. No upward manifest search in v0.1.

| Proposed command | Required behavior |
| --- | --- |
| `apolune init` | Create an offline starter and sources in an empty destination; never overwrite. |
| `apolune validate` | Strict manifest/native-source validation, no network or process execution. |
| `apolune doctor` | Read-only prerequisite, version, path and shadowing diagnostics. Document any version subprocesses; no installs or MCP startup. |
| `apolune plan` | Read-only deterministic diff with create/update/noop/conflict/retained/blocked findings. |
| `apolune plan --out plan.json` | Explicitly write a reviewable, content-bound plan; no target changes. |
| `apolune apply --plan plan.json` | Verify the saved plan against current inputs, show summary, ask before writing. |
| `apolune apply --plan plan.json --yes` | Apply that exact reviewed plan noninteractively; stale plans still fail. |
| `apolune import --out imported/` | Export candidates to a new directory; no native writes, execution or ownership adoption. |
| `apolune verify` | Compare desired, observed and owned state; report configuration conformance and prerequisite gaps separately. |
| `apolune verify --probe-mcp --resource project-tools` | Explicit execution opt-in for a bounded connection/capability check of that declared server. |

Add `--json` to diagnostic commands with a versioned result envelope. Do not print secret values. Standard result codes: `0` successful/conformant; `1` unexpected operational failure; `2` invalid input/unsupported capability; `3` drift or planned changes; `4` conflict, unmet prerequisite, stale plan, lock contention, or blocked safety check. A successful apply returns `0`; a successful plan with actionable changes returns `3`, including when `--out` succeeds. Warnings alone return `0`. Document precedence when several findings occur: 1, then 2, then 4, then 3, then 0.

First use after building/installing Apolune:

```sh
apolune validate
apolune doctor
apolune plan --out plan.json
# Inspect plan.json and the readable diff; plan may return 3 for expected changes.
apolune apply --plan plan.json
apolune verify
apolune plan
```

Interactive apply shows the concrete changes before confirmation. Noninteractive apply without `--yes` must fail rather than hang. Neither apply mode installs software or starts MCP servers. Trusting a repository or enabling native tools in Copilot remains a separate user action.

## 8. Safe reconciliation and local records

Store local data under repository-root `.apolune/`: ownership state, lock, transaction journal, and backups. Recommend Git-ignoring `.apolune/` and plan output; never silently edit an existing `.gitignore`. State is an ownership/safety journal, not authoritative desired configuration, and is never committed or shared as a portability mechanism.

Ownership records contain schema version, environment name, adapter compatibility identity, resource ID, target path/JSON key, last-applied digest, and skill inventory. No credential values. State loss must produce unmanaged collisions, not silent takeover. Missing or corrupt ownership records block updates to existing targets. Absence of state on a fresh clone is normal if target artifacts are absent; if generated files were committed, explicit adoption is necessary. v0.1 has no adoption command: use import and a clean test checkout instead of guessing ownership. Recommend committing sources and manifest, leaving generated artifacts local until an explicit adoption design exists.

Rules:

1. **Observe:** snapshot manifest, source bytes/modes, native documents and ownership. Lock only on apply; plan creates no lock/state directories unless explicitly saving output.
2. **Validate:** reject unsupported features, invalid provider data, missing prerequisites, unsafe paths and destination overlap before any target write. Detect `.mcp.json` and relevant nested overrides; report the launch-directory scope actually checked.
3. **Plan:** bind operations to input digests, adapter version, repository identity, normalized target paths and observed state. Plans contain structured operations and redacted display diffs, not an arbitrary filesystem script. Re-render and recompute permitted operations at apply time; matching a supplied hash alone does not make an untrusted plan safe.
4. **Classify:** absent destination -> create. Owned destination equal to last-applied -> safe update/noop. Owned destination changed locally -> conflict, even if a desired update also exists. Existing unowned destination -> conflict, even when bytes match. Never infer ownership from similarity.
5. **Preserve:** changes to unrelated MCP entries remain unmanaged and survive apply. Changes to an owned MCP entry conflict. Any observed shared-document change after planning makes the saved plan stale and requires a new plan. Skill files not present in its owned inventory are protected: additions or removals trigger conflict rather than being swept away.
6. **Retain:** a resource removed from the manifest, an ID rename, a destination change, or a removed file inside a skill must never cause automatic deletion. Retain old artifacts/ownership as orphans and report them; block mutations that require deleting or replacing a directory layout. No `--force`, prune, or destroy in v0.1. Users resolve intentional removals manually and then replan.
7. **Apply:** acquire an exclusive repository lock, reject a pending recovery journal, re-read and compare all preconditions, validate every operation again, stage outputs beside destinations, and back up original bytes/modes privately. Replace files atomically using platform-safe operations. Recheck file identity/containment at mutation boundaries to defend against symlink races; ordinary path normalization alone is insufficient.
8. **Commit:** journal each completed operation, verify written representations, then atomically save ownership and mark transaction complete. Atomic rename is a per-file guarantee, not a multi-file transaction.
9. **Recover:** on failure, restore touched units from the journal only if they still match the transaction's written version; otherwise stop with exact recovery instructions and keep backups. On restart, detect unfinished transactions before planning another apply. Test interrupted target writes and interrupted state commit separately. No claim of universal rollback or security against hostile processes running as the same OS user.

Ownership updates for skill additions and metadata changes must be transactional too. Protect the journal and backups with owner-only permissions where supported. Reject symlinked state directories. Lock release and stale-lock recovery must be deliberate and verified, not based solely on elapsed time.

## 9. Import and verification

Import discovers only supported repository locations within the declared scope. It copies native agent/instruction/skill sources into a new `imported/agent-infra/` tree and writes a candidate `imported/apolune.yaml` referring to those files. It never overwrites output, edits native config, adopts resources, or treats existing content as instructions to execute.

Representable MCP entries become declarations; credentials, absolute machine-specific commands, unknown fields and unsupported transports produce redacted diagnostics and an omitted-resource list. Never silently call a partial import complete. Report shadowed definitions and duplicates. Restrict exports to validated regular files; no home-directory crawl. Importing does not solve ownership of existing destinations: applying a candidate against the original repository will intentionally conflict in v0.1. The supported round trip is import -> review -> apply to a clean repository -> compare representable native semantics.

Default verify is read-only and offline: schema validity, source integrity, desired/observed comparison, ownership consistency, path containment, executable resolution and shadowing. Separate **configuration conforms**, **prerequisite found**, **protocol connection verified**, and **loaded by Copilot**. None implies the others. Default verify cannot attest that Copilot loaded the files or that a tool works end to end.

`--probe-mcp` authorizes executing the selected configured process, which may itself have side effects. Use the official SDK with a pinned tested version and a documented compatibility policy; do not hand-code a guessed protocol handshake. Connect, negotiate as supported by that SDK/server version, optionally list declared capabilities/tools, invoke no application tools, limit stdout/stderr and total time (10-second default), then close and terminate the process group if necessary. Report unsupported versions, malformed messages and timeout distinctly. Never auto-upgrade packages to make a probe pass. [Official Go SDK protocol lifecycle documentation](https://go.sdk.modelcontextprotocol.io/protocol/).

An optional manual Copilot smoke check can confirm discovery using the installed client's documented inspection UI/commands. It must not require paid model calls in normal CI, bypass folder trust, enable all permissions, or count as an automated guarantee until version-tested.

## 10. Bootstrap and MCP dependencies

Keep three layers separate: installing Apolune; preparing developer runtimes/server packages; registering native configuration. Apolune owns only the third in v0.1.

- **Apolune:** distribute versioned standalone binaries with checksums and source build instructions. Pin versions in team bootstrap documentation; do not rely on a moving latest URL. Packaging is a release task, not a prerequisite for the first local slice.
- **Copilot:** user installs and authenticates it separately. Doctor identifies the executable/version and reports missing or untested versions; Apolune does not handle account sign-in or policy settings.
- **MCP server:** user supplies the installed command and reviewed configuration. Doctor reports missing commands with concrete manual remediation. Missing dependencies block configuration apply for that MCP resource; plan/default verification never auto-download or auto-run a server.
- **Node/npm/npx:** an npx-based launch requires Node and npm/npx to exist first. Check the actual commands; do not assume installing Apolune supplied them. `npx` may fetch and execute packages at native client launch even if apply itself is offline. A direct preinstalled server executable is the preferred MVP path.
- **Other ecosystems:** uv/uvx, Python, containers and system binaries remain external prerequisites. Diagnose what is missing; do not build package-specific installers.

mise may be an optional external installation tool, not an embedded universal dependency solver. Users install it separately using an official method. If already used by the project, exact versions and a committed mise lockfile can improve runtime repeatability. `mise exec` can select a tool environment and may install missing tools; a launch wrapper therefore changes network/execution behavior and must be reviewed. Do not modify shell startup files, auto-trust configs, vendor mise inside Apolune, or install it with an unreviewed download-and-execute pipeline. [mise getting started](https://mise.jdx.dev/getting-started), [installation options](https://mise.jdx.dev/installing-mise.html).

Pinning only a top-level npm/uv package or runtime does not lock transitive packages, downloaded browser binaries, OS libraries or service state. The manifest's reproducibility claim is bounded by external lockfiles and prerequisite documentation. Apolune v0.1 does not generate a universal dependency lockfile.

If a later release adds bootstrap assistance, start with explicit, previewed delegation to existing tools in a separate command. That future command is not part of the MVP command set or acceptance criteria.

## 11. Tests and acceptance criteria

Automated tests must exercise meaningful safety properties, not just duplicate rendering logic:

| Area | Required evidence |
| --- | --- |
| Loader/schema | Supplied example passes; unknown versions/fields, duplicate IDs/keys, invalid variants, traversal and collisions fail. |
| Provider fixtures | Native instructions, profiles, skills and MCP JSON match official documented structure for a recorded tested Copilot version; unsupported data is diagnosed. |
| Planner | Same inputs yield same ordered plan; plan/default verify/import never spawn servers, use network, or mutate target/state. Explicit output creation is isolated. |
| Reconciliation | First apply creates expected artifacts; second plan is noop; source edit updates owned targets; local edits/unowned collisions block all writes. |
| Preservation | Unmanaged MCP keys survive; unknown native fields preserved or blocked; removed resources and skill files retained; no recursive deletion. |
| Plan integrity | Modified source, state, native file, adapter identity, repository location, or tampered plan is rejected before writing. |
| Filesystem | Symlink ancestors/state, race simulations, case collisions, permissions, concurrent applies and out-of-root targets fail safely. |
| Recovery | Inject a failure at every write/journal/state boundary; rollback or recovery preserves original content and never overwrites intervening edits. |
| Import | Export makes no ownership changes, redacts secrets, reports omissions, and round-trips supported semantics into a clean fixture repo. |
| Diagnostics/probe | Missing executable, untested version, timeout, bad protocol and cleanup tested with a local fake server; never call application tools. |

Use temporary directories and fake home/Copilot-home values. Tests must never touch the developer's real settings. Separate offline default tests from explicitly enabled integration checks. Use the official SDK for probe interoperability and a small fake server for error-path tests. Native client integration is version-attributed and optional in ordinary contributor CI.

Release gate: every required criterion above passes on qualified hosts; minimal starter validates without MCP packages; readable and JSON reports agree; docs disclose support limits; no unexpected writes, installs, process starts or deletions occur. A measured second-machine replay must reproduce managed configuration with documented prerequisites and produce a noop plan.

## 12. Milestones and concrete handoff

| Milestone | Work | Acceptance |
| --- | --- | --- |
| M0: contract and evidence | Create module, license proposal, schema, offline example, adapter evidence and compatibility fixtures. | Example and negative fixtures validate; tested host/client assumptions recorded. |
| M1: smallest complete slice | Implement init/validate/plan/apply/verify for one instructions resource, ownership, saved-plan preconditions, lock and journal. | Create -> verify -> noop; local edit blocks writes; injected failure recovers. |
| M2: remaining file resources | Add native agent profiles, skills and non-destructive file inventory handling. | Native fixture rendering passes; conflicting and removed files remain protected. |
| M3: MCP configuration | Add existing local executable registration, shared JSON merge, prerequisite diagnostics and optional SDK-based probe. | No install/server startup on apply; unmanaged entries preserved; explicit probe cleans up on failure. |
| M4: import and release | Candidate export, omission reporting, CLI documentation, qualified-host CI, binary packaging/checksums. | Import to clean repo round trip; documented second-machine replay; all release gates pass. |

Start Codex with: **Read AGENTS.md and PROJECT_BRIEF.md. Scaffold the repository and implement M0, then M1 as a tested vertical slice. Keep unimplemented commands explicit rather than returning fake success. Treat future milestones as scope constraints, not permission to add runtime/package management.**

Before broadening scope, resolve these with evidence: tested Copilot version range; correct working-directory behavior for MCP relative arguments; whether secret references can be rendered safely; an explicit ownership-adoption design; exact dotsagents project identity and overlap; host-specific locking/rename safety. Unknowns block only the affected capability, not offline manifest validation or the initial instructions slice.
