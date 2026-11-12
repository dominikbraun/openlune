# OpenLune architecture and contracts

This document owns current technical decisions. **Current** describes implemented
behavior; **planned** describes agreed requirements for later slices; **open**
means the interface is not settled. Product priorities and slice status live in
[PROJECT_BRIEF.md](PROJECT_BRIEF.md). Do not accept future declarations merely
because they appear in a product example.

## Boundaries and dependencies

The root module is `github.com/dominikbraun/openlune` (Go 1.27.3). Implementation
packages start under `internal/`; a public Go API is not required.

- `cmd/openlune` wires dependencies. The CLI handles arguments, presentation and
  confirmation; the `OpenLune` application service delegates command operations
  to focused services. `cli.Run` receives context, arguments, repository root and
  application explicitly; its options group input, output, error output and interactivity.
- Manifest loading/validation is separate from client-independent `spec.Setup`.
  Resolution copies source bytes, capability lists and optional settings; callers
  must not mutate manifest state through resolved specs. Specs/artifacts are
  in-memory contracts, not persistence schemas.
- `client` defines AI-client identities (such as `copilot-cli`, not a model vendor).
  `adapter` defines the integration contract. Each concrete adapter owns native
  formats, embedded templates, output/discovery paths, capability maps, setting
  validation, disclosures and adapter revision. Registration is explicit and
  unique, with no default client. Shared workflow/encoding code has no client branches
  or native policy; adding a client extends its adapter and catalog.
- Adapters deterministically compile specs into desired artifacts and structured
  disclosures, without filesystem writes, downloads or process execution. The
  contract is `Definition() Definition`, `Compile(spec.Setup) (Compilation, error)`,
  and `AllowsNativePath(string) bool`. Definitions declare instruction discovery
  locations; planning uses them for overlap checks and validates output paths.
- Planning compares desired artifacts, observed files and ownership. Verification
  inspects managed state. Application writes through one guarded file boundary;
  compilation alone neither establishes ownership nor authorizes mutation.
- Keep capability mapping, mise acquisition/provisioning, initialization and file
  application focused. Shared-document edits need their own structured
  representation before implementation. No general transaction framework is required.

## Manifest and sources — current

The default is `openlune/manifest.yaml`; `openlune.yaml` is illustrative, never a
fallback. `--manifest` accepts another repository-relative path. The supplied
working directory is the target root; no Git/ancestor discovery runs. Sources
resolve relative to, and remain beneath, the manifest directory. Native outputs
resolve relative to the target root.

Format version `"0.1"` is independent of the executable release. The typed YAML
loader (`go.yaml.in/yaml/v3`, `KnownFields(true)`) requires exactly one document
and at least one project instruction or agent. Unknown fields, duplicate keys,
unsupported versions, invalid names/paths, blank required values, duplicate native
names, and unknown/duplicate capabilities fail clearly. Unimplemented fields fail
even when empty. Both clients' settings are validated during loading; loading
neither selects nor remembers a client and returns no partial manifest on error.

| Declaration | Meaning |
| --- | --- |
| `instructions.source` | Optional singleton instructions resource; source required when declared. No `project` key. |
| `agents.<id>` | Stable ownership identity; optional `name` defaults to ID. Renaming ID does not adopt an artifact. |
| `agents.<id>.description` | Required nonblank string. |
| `agents.<id>.instructions` | Required Markdown prompt source, separate from native configuration. |
| `agents.<id>.capabilities` | Optional list of `files.read`, `files.find`, `files.search`. |
| `agents.<id>.clients.<client>` | Only `copilot-cli` and `claude-code`; optional capabilities, model and effort. |

IDs/native names match `[a-z][a-z0-9]*(?:-[a-z0-9]+)*`, at most 64 ASCII
characters. Description/model/effort strings pass a nonblank check and retain their
values. Model and effort exist only under the selected client's settings; there
are no shared equivalents or defaults from another client's block. Adapters must
preserve explicit settings or reject them, never substitute values.

Omitted capabilities inherit client defaults; `[]` requests no optional tools.
A client list replaces the shared list, while omission preserves it. Preserve
nil versus explicit empty lists and omitted versus explicit settings throughout
resolution. Current adapters reject empty lists pending qualification.

Ordinary YAML anchors, aliases, merges, scalar tags and scalar-to-string
conversion use library behavior. Optional null means omission, including
`capabilities: null`; it does **not** mean zero tools. Required null fails
validation. No YAML tags execute code. Decode errors include manifest path and
available library field/line information; semantic/source errors identify the
field/path without promising custom columns or full nested decode paths.

Paths reject absolute paths, any `..` component, backslashes, colon/drive syntax,
initial tilde, NUL, and values cleaning to `.`. Normalize slash paths, repeated
separators and `.` components. Confine opens with `os.Root`. The manifest cannot
be a symlink; relative source/directory symlinks may stay within the relevant
root, including a manifest-directory symlink within the repository. Its opened
directory becomes the source boundary. Absolute, escaping, dangling and looping
links fail.

Sources must be regular, nonblank UTF-8 files without NUL. Preserve accepted
bytes, including a BOM (which alone is not nonblank content). Agent prompts reject
`---` as the first nonblank line after an optional BOM: move frontmatter into the
manifest. Project instruction text, including frontmatter-shaped text, passes
through without metadata interpretation. Do not extend the agent rule to future
`SKILL.md` files. OpenLune evaluates no includes, commands, templates, environment
substitutions or URLs in source text.

## Selection, rendering and capability mapping — current

Resolve the client from explicit `--client`, saved repository choice, then an
interactive prompt. Without a choice/prompt, fail with actionable guidance. Never
select silently from installed clients. Plan/apply persist successful explicit or
interactive choices; verify only reads. Persistence/cancellation errors propagate;
reusing a saved choice does not rewrite it.

`.openlune/selection.json` contains `{"version":1,"client":"copilot-cli"}`.
Require version 1, a known client, no unknown fields/trailing values. Missing state
means no choice; malformed state fails unless replaced by an explicit choice.
That replacement cannot bypass path checks or confer ownership.

| Client | Project instructions | Agents | Explicit settings |
| --- | --- | --- | --- |
| Copilot CLI | `.github/copilot-instructions.md` | `.github/agents/<name>.agent.md` | Model/effort rejected. |
| Claude Code | `CLAUDE.md` | `.claude/agents/<name>.md` | Native model identifiers; effort `low`, `medium`, `high`, `xhigh`, `max`. |

Adapters use fixed embedded templates with safely encoded typed metadata; source
instruction text is never evaluated as a template. Rendering is deterministic,
with byte-preserving prompt bodies and project instructions. Plans disclose exact
granted tools, configured/inherited settings, client override/fallback behavior
and compatibility limits.

Explicit capabilities are requirements. Each native tool declares its full
capability footprint and output order. The shared pure resolver rejects missing
mappings and unrequested grants, deduplicates tools in adapter order, and copies
returned metadata. No shell fallback or implicit expanding namespace wildcard is
allowed. Copilot maps `files.read` to `read` and the combined find/search request
to `search`; requesting only one of find/search would overgrant and fails. Claude
maps these separately to `Read`, `Glob`, `Grep`.

Inheritance, empty-list policy and injected workflow mechanisms belong to each
adapter. Disclose client-injected mechanisms and reject contexts where they
contradict explicit restrictions. A tool allowlist does not enforce a universal
sandbox, filesystem scope or approval policy; shell access can defeat a nominal
read-only tool selection.

Both renderers remain **documentation-backed and runtime-unqualified**. Reference
fixtures for Copilot CLI 1.0.107 and Claude Code 2.1.318 record provenance and limits
in [compatibility evidence](internal/adapter/testdata/compatibility/README.md).
Neither adapter advertises runtime-qualified resources/contexts. Actual discovery,
tools, model/effort and zero-tool behavior need version/context-specific checks;
file placement or successful `verify` is not that evidence.

## Plan, apply, verify and ownership — current

Commands accept `--manifest` and `--client`; noninteractive apply requires `--yes`.
Plan is offline and executes no package/initialization code. Planning computation
is pure, but the command may save a local client choice. Preview configuration
changes, mappings, settings, retained resources and limitations; escape terminal
controls in previews while preserving generated source bytes.

Apply computes a fresh plan, asks for confirmation (or uses `--yes`), then
recomputes once. If the reviewed result changed, stop and require another apply.
Refusal/EOF publishes no native files, although selection may have been saved.
`--yes` never bypasses conflicts. Verify checks managed file consistency without
writes or client execution. No saved executable plans, persisted approval or
repository inode binding is used.

`.openlune/ownership.json` version 1 records client, whole-file resource identity,
path and content hash. Block unowned destinations **even if bytes match**, local
edits/missing owned files, ID renames at owned paths, malformed state and
different-client ownership. Retain removed resources and their ownership; never
automatically delete or adopt them. Permission bits are not drift or ownership;
older permission fields are ignored. Unchanged apply rewrites neither files nor
ownership. Known instruction discovery overlap is diagnosed; switching clients
must not delete previous outputs or promise comprehensive isolation.

Commit manifest/source/lock inputs rather than generated outputs: a fresh clone
cannot adopt committed generated files. Lost state never authorizes takeover.
Users must explicitly relocate/remove conflicting native configuration before
replanning; no implicit merge, adoption or overwrite mode exists. Future JSON-entry
ownership must preserve unrelated entries and reject entry collisions/edits.

The shared writer uses repository-relative `os.Root` access, rejects symlink path
components/non-regular targets, checks observed contents and atomically publishes
sibling temporary files. New private directories/files use 0700/0600; new native
files use 0644 and updates preserve permissions observed by the writer. Selection
uses this writer too. Ordinary failures clean temporary files; abrupt termination
may leave them. No filesystem sync/power-loss durability guarantee is made.

Run one apply per checkout: there is no process lock. Files are written
sequentially, ownership last. Failure/interruption can leave partial output and
old/missing ownership; report completed writes where possible. There is no durable
completion log, automatic retry, rollback or repair. Inspect outputs against the
manifest/previous configuration, preserve edits, restore previously owned content
or relocate new unowned outputs, then replan. Never delete ownership to bypass
conflicts. Legacy `transaction.json` blocks apply for manual resolution; old lock
files are ignored.

Path confinement is not protection against hard links, mounts or hostile
concurrent directory replacement. Loading is not an atomic input snapshot;
concurrent edits/applies and termination may require manual repair. Do not add
journals, publication evidence or exhaustive crash/race machinery without a
concrete product need.

## Provisioning and initialization — planned

These requirements do not expand the current accepted manifest subset.

- Delegate installation to managed mise. Each release pins a tested mise version
  and trusted platform digests; use its absolute path and private controlled
  configuration, never personal/project mise settings or a `PATH` discovery.
  Isolate inherited `MISE_*` variables and each server's resolved environment.
- MCP `install` and `initialize` are independently optional. Without install,
  resolve the command externally, diagnose prerequisites and leave ownership with
  the user. `install.package` identifies a source; candidate backends include
  `npm:`, `pypi:`, `dotnet:` and `github:` release distributions. A repository or
  library is not necessarily installable; Java runtime and JAR acquisition differ.
  `install.requires` and `install.options` remain proposals with open schemas.
- Commit `openlune.lock` beside the manifest, preserving supported native lock
  sidecars. Record platform, backend/recipe identity, exact versions, integrity and
  transitive-lock coverage. A top-level version alone is not full reproducibility.
  Each server's runtime selection must remain independent, even if mise reuses installs.
- Planning stays offline: show declared install/init work and locked artifacts,
  labeling missing/stale resolution **unresolved**. Missing dependencies can be
  planned work. Explicit apply/lock/future provision may acquire mise; a separate
  lock command remains optional. Prefer: validate native conflicts, resolve missing
  data, review concrete operations, install, initialize, then publish configuration.
  Disclose preparation effects and partial completion; arbitrary package/command
  effects are not rolled back.
- Initialize after installation from the repository root in the selected environment.
  Show command/arguments before execution and use a direct argument vector, no
  implicit shell. Save a local success receipt keyed by server ID and command/install
  identity. Changed commands/versions require an explicit rerun decision; failures
  or interruptions remain incomplete with explicit retries and possible manual cleanup.
  Never infer success from a directory. Missing state cannot prove prior execution.
- The AI client launches stdio servers; OpenLune is not a background supervisor.
  Managed launch must validate/use applied absolute executables and environments,
  never fall back to unrelated `PATH` tools, resolve versions, download or initialize.
  Missing/invalid installations fail with `openlune apply` guidance. Unchanged valid
  inputs, installs, receipts and outputs cause no installs, initialization or writes.
- MCP tool exposure does not grant agent access. Agent references, native-tool
  additions (`nativeTools` is only a proposal), skills, HTTP transport, credentials
  and automations need separate contracts and qualification.

### Managed mise boundary — current

`internal/mise.Downloader` takes an absolute private storage directory and explicit
HTTP client with finite positive timeout; construction performs no I/O. `Lookup`
verifies without writes/downloads (missing files match `os.ErrNotExist`); `Ensure`
verifies reuse or explicitly downloads, but never executes mise/installs tools.
Commands do not call it. Caller storage policy remains open.

Only mise 2026.11.6/macOS arm64 is pinned; other acquisition platforms fail. Exact
asset, size, digest and integration reproduction are in the
[qualification record](internal/mise/testdata/qualification/README.md) and code.
Store at `mise/<version>/<os>-<arch>/mise`. Stream into a new 0600 sibling temp
file, bounded to expected size plus one, verify size/SHA-256, chmod 0700 and publish
atomically without replacing a concurrent destination. Reject HTTP/read/integrity
failures; ordinary failures clean staging and permit retry.

New directories are 0700. Reject symlinks/non-directory parents at/below storage
and non-regular binaries. Reused binaries must be owner-executable and not
group/world-writable; invalid files require inspection/removal, never silent
replacement. Preserve existing directory permissions. Callers supply trusted
ancestors and serialize acquisition per storage directory. `os.Root` does not
protect against hostile replacement, hard links/mounts or post-verification edits.
Cross-process coordination, offline import, self-update and generic cache recovery
are deferred.

The bounded npm/CodeGraph pre-check selects the first backend candidate, not
production provisioning or client qualification. Preserve its native lock/sidecar;
distinguish launcher Node 24.22.3 from bundled Node 24.16.0. Bare `mise exec` can
fall back to PATH even with auto-install disabled. For 3b, validate applied paths
and bundle, invoke the applied absolute command, disable CodeGraph downloads and
isolate its fallback cache. Persisted launch records/verification depth remain
open. See the qualification record for exact commands, observed MCP handshake and limits.

## Verification practice

Use temporary repositories/fake homes, never contributor configuration. Ordinary
tests need no network, installed clients or paid model calls. Focused tests cover
schema/source/selection failures, rendering/mappings, create → verify → no-change,
ownership/collisions, confirmation changes, retained resources, permission changes,
partial-write/manual repair, and mise integrity/acquisition failures. The mise
real-download check is opt-in. Record actual version/context-specific client
execution before claiming runtime qualification; offline fixtures alone cannot do so.
