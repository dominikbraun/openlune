# OpenLune architecture and contracts

This document records technical decisions. **Current** means implemented.
**Planned** means agreed work for a later slice. **Open** means the interface is
not settled. Product priorities and slice status live in
[PROJECT_BRIEF.md](PROJECT_BRIEF.md). A product example does not make an
unimplemented declaration valid.

## Boundaries and dependencies

The root module is `github.com/dominikbraun/openlune` (Go 1.27.3). Implementation
packages start under `internal/`; a public Go API is not required.

- `cmd/openlune` wires dependencies. The CLI handles arguments, presentation and
  confirmation; the `OpenLune` application service delegates command operations
  to focused services. `cli.Run` receives context, arguments, repository root and
  application explicitly; its options group input, output, error output and interactivity.
- Manifest loading and validation are separate from `spec.Setup`, which holds
  client-independent settings. Resolution copies source bytes, capability lists
  and optional settings. Callers can change a resolved setup without changing the
  manifest. Specs and artifacts are used in memory; they do not define file formats.
- `client` identifies AI clients such as `copilot-cli`, rather than model vendors.
  `adapter` defines how OpenLune integrates with them. Each adapter owns its native
  formats, templates, output and discovery paths, capability mappings, setting
  checks, review information and revision. Adapters are registered explicitly,
  once each, with no default client. Adding a client changes its adapter and
  catalog, not shared workflow or encoding rules.
- Adapters render specs into desired files and review information. The same input
  produces the same output. Rendering does not write files, download dependencies
  or run processes. The interface is `Definition() Definition`,
  `Compile(spec.Setup) (Compilation, error)`, and `AllowsNativePath(string) bool`.
  Definitions list where clients discover instructions. Planning uses those paths
  to check for overlap and validates output paths.
- Planning compares desired files with existing files and recorded ownership.
  Verification checks managed state. Application uses one shared writer with path
  and content checks. Rendering a file does not grant ownership or permission to write it.
- Keep capability mapping, mise downloading, tool installation, initialization and
  file writing focused on their own tasks. Editing entries in a shared document
  needs its own data model before implementation. A general transaction framework
  is not required.
- Mise manages runtimes and packages. It interprets tool and version requests,
  chooses backends, resolves dependencies, installs tools and builds their environment.
  OpenLune coordinates that work, shows it for review, manages private storage,
  publishes configuration and checks the saved installation state. Use mise's
  supported interfaces and results. Preserve its lock data without interpreting
  it. Rules for one package or runtime must not become rules for every tool.
  `internal/mise.Client` owns this integration, including configuration, commands,
  native lock files and response decoding. `internal/provision` uses typed resolve
  and install results. It owns reuse decisions, OpenLune records, path checks,
  installed-file inventories and direct launch. The
  [provisioning contract](#locked-installation-and-launch--current-internal-only)
  lists current platform limits and tested combinations.

## Manifest and sources — current

The default is `openlune/manifest.yaml`; `openlune.yaml` is illustrative, never a
fallback. `--manifest` accepts another repository-relative path. The supplied
working directory is the target root; no Git/ancestor discovery runs. Sources
resolve relative to, and remain beneath, the manifest directory. Native outputs
resolve relative to the target root.

Manifest format `"0.1"` is versioned separately from the executable. The typed YAML
loader uses `go.yaml.in/yaml/v3` with `KnownFields(true)`. It requires exactly one
document and at least one project instruction or agent.

Loading rejects unknown fields, duplicate keys, unsupported versions, invalid names
or paths, blank required values, duplicate native names, and unknown or duplicate
capabilities. Unimplemented fields fail even when empty. Loading validates both
clients' settings without choosing or saving a client. On error, it returns no
partial manifest.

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

YAML anchors, aliases, merges, scalar tags and conversion of scalars to strings
follow the library's behavior. Optional null values count as omitted. For example,
`capabilities: null` does **not** request zero tools. Required null values fail
validation. YAML tags do not execute code.

Decode errors include the manifest path and any field or line information from the
library. Validation and source errors identify the field or path involved. They do
not promise column numbers or a complete path through nested YAML fields.

Paths must be relative. Reject any `..` component, backslashes, colons or drive
syntax, an initial tilde, NUL, and paths that become `.` after cleaning. Normalize
slash paths, repeated separators and `.` components. Use `os.Root` to keep file
access within the allowed directory.

The manifest file cannot be a symlink. Relative source and directory symlinks are
allowed when they stay within the relevant root. This includes a symlink to the
manifest directory within the repository. Once opened, that directory is the
boundary for source reads. Absolute, escaping, dangling and looping links fail.

Sources must be regular files containing nonblank UTF-8 text without NUL. Keep
accepted bytes unchanged, including a byte order mark (BOM). A BOM alone does not
count as nonblank content.

Agent prompts cannot start with `---` as the first nonblank line after an optional
BOM. Put that frontmatter in the manifest instead. Project instructions pass
through unchanged, including text shaped like frontmatter. This agent rule does
not apply to future `SKILL.md` files. OpenLune does not evaluate includes, commands,
templates, environment substitutions or URLs in source text.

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

Explicit capabilities are requirements. Each native tool must list every
capability it grants and its output order. The shared resolver rejects missing
mappings and tools that grant unrequested capabilities. It emits each tool once
in adapter order and copies returned metadata. It does not change inputs, fall
back to a shell, or use a namespace wildcard that could grant more tools later.

Copilot maps `files.read` to `read`. Its `search` tool combines finding files and
searching content, so callers must request both capabilities. Requesting only one
would grant more than requested and fails. Claude maps the three capabilities
separately to `Read`, `Glob`, and `Grep`.

Each adapter defines inheritance, empty-list behavior and how it handles tools
or workflow features added by the client. Show those additions during review.
Reject execution contexts where they contradict explicit restrictions. A tool
allowlist does not define a universal sandbox, filesystem boundary or approval
policy. Shell access can bypass an otherwise read-only tool selection.

Both renderers follow documentation, but their **client runtime behavior has not
been verified**. The [compatibility evidence](internal/adapter/testdata/compatibility/README.md)
records sources and limits for Copilot CLI 1.0.107 and Claude Code 2.1.318.
Neither adapter lists resources or execution contexts as runtime-tested.

Actual discovery, available tools, model and effort behavior, and zero-tool launch
need checks for each client version and execution context. Putting files in the
expected location or passing `verify` does not establish those behaviors.

## Plan, apply, verify and ownership — current

Commands accept `--manifest` and `--client`. Noninteractive apply requires `--yes`.
Plan works offline and runs no package or initialization code. Computing a plan
does not change state, though the command may save a local client choice. The
preview shows configuration changes, mappings, settings, retained resources and
limits. Escape terminal controls in previews without changing generated source bytes.

Apply computes a fresh plan, asks for confirmation (or uses `--yes`), then
recomputes once. If the reviewed result changed, stop and require another apply.
Refusal/EOF publishes no native files, although selection may have been saved.
`--yes` never bypasses conflicts. Verify checks managed file consistency without
writes or client execution. No saved executable plans, persisted approval or
repository inode binding is used.

`.openlune/ownership.json` version 1 records the client, whole-file resource ID,
path and content hash. Apply fails for:

- Unowned destinations, **even if their bytes match**.
- Local edits or missing owned files.
- A changed resource ID at an owned path.
- Malformed state or ownership belonging to another client.

Keep outputs and ownership for removed declarations. Never delete or adopt them
automatically. Permission changes do not count as drift or ownership; older
permission fields are ignored. An unchanged apply rewrites neither files nor
ownership. Report known overlaps in instruction discovery. Switching clients must
not delete previous outputs or promise complete isolation.

Commit manifest/source/lock inputs rather than generated outputs: a fresh clone
cannot adopt committed generated files. Lost state never authorizes takeover.
Users must explicitly relocate/remove conflicting native configuration before
replanning; no implicit merge, adoption or overwrite mode exists. Future JSON-entry
ownership must preserve unrelated entries and reject entry collisions/edits.

The shared writer accesses repository-relative paths through `os.Root`. It rejects
symlinks in path components and targets that are not regular files. It checks the
observed contents, then atomically publishes a temporary file from the same directory.
Selection uses this writer too.

New private directories use 0700, private files use 0600, and native files use 0644.
Updates preserve the permissions observed by the writer. Ordinary failures remove
temporary files; abrupt termination may leave them behind. The writer does not
sync the filesystem or guarantee that writes survive a power loss.

Run one apply at a time per checkout; there is no process lock. Files are written
one at a time, with ownership last. Failure or interruption can leave partial
output and old or missing ownership. Report completed writes where possible.
There is no durable completion log, automatic retry, rollback or repair.

Before retrying, compare outputs with the manifest and previous configuration.
Preserve user edits, restore previously owned content or move new unowned outputs,
then plan again. Never delete ownership to bypass conflicts. Legacy
`transaction.json` blocks apply until resolved manually. Old lock files are ignored.

Path checks do not protect against hard links, mounts or hostile directory
replacement during an operation. Loading does not capture all inputs at one
instant. Concurrent edits or applies, and interrupted operations, may require
manual repair. Add journals, records proving publication or extensive crash and
race handling only when a concrete product need calls for them.

## Provisioning and initialization — planned

These requirements do not expand the current accepted manifest subset.

- Delegate installation to managed mise. Each release pins a tested mise version
  and trusted digests for supported platforms. Use its absolute path and private
  configuration. Do not find mise through PATH or load personal or project mise
  settings. Exclude inherited `MISE_*` variables and isolate each server's environment.
- MCP `install` and `initialize` are optional and independent. Without install,
  resolve an externally managed command, report missing prerequisites and leave
  ownership with the user. `install.package` identifies a source. Candidate
  backends include `npm:`, `pypi:`, `dotnet:` and `github:` release distributions.
  A repository or library is not necessarily installable. Acquiring a Java runtime
  is separate from acquiring a JAR. `install.requires` and `install.options` are
  proposals; their schemas are still open.
- Commit `openlune.lock` beside the manifest and keep supported native dependency
  lock files with it. Record the platform, backend and recipe identity, exact
  versions, integrity data, and which transitive dependencies are locked. Pinning
  only the top-level version does not make every dependency reproducible. Each
  server chooses its runtimes independently, even if mise reuses installations.
- Planning stays offline. Show declared installation and initialization work and
  locked artifacts. Label missing or stale resolution **unresolved**; missing
  dependencies can be planned work. Explicit apply, lock or a future provision
  command may acquire mise. A separate lock command remains optional. Prefer this
  order: check native conflicts, resolve missing data, review concrete operations,
  install, initialize, then publish configuration. Show preparation effects and
  partial completion. Arbitrary package and command effects are not rolled back.
- Initialize after installation, from the repository root in the selected
  environment. Show the command and arguments first, then execute them directly
  without an implicit shell. Save a local success receipt tied to the server ID,
  command and installation identity. A changed command or version needs an explicit
  rerun decision. Failed or interrupted initialization stays incomplete and needs
  an explicit retry, possibly after manual cleanup. A directory's existence does
  not prove success. Missing state cannot prove that initialization already ran.
- The AI client launches stdio servers. OpenLune does not supervise background
  processes. Managed launch checks and uses the saved absolute executable and
  environment. It must not fall back to unrelated PATH tools, resolve versions,
  download or initialize. Missing or invalid installations fail with
  `openlune apply` guidance. When inputs, installations, receipts and outputs are
  unchanged and valid, apply does not install, initialize or write anything.
- Exposing an MCP tool does not grant an agent access to it. Agent references,
  native-tool additions, skills, HTTP transport, credentials and automations need
  their own contracts and runtime checks. `nativeTools` is only a proposal.

### Managed mise boundary — current

`internal/mise.Downloader` receives an absolute private storage directory and an
HTTP client with a finite positive timeout. Creating it reads and writes no files
and makes no network requests.

`Lookup` verifies the stored binary without writing or downloading. Missing files
return an error matching `os.ErrNotExist`. `Ensure` verifies an existing binary
or downloads it if missing. Neither method runs mise or installs tools. CLI commands
do not call the downloader yet. The provisioning service supplies private storage;
the CLI's default storage location is still open.

Only mise 2026.11.6 on macOS arm64 is pinned. Other download platforms fail.
The [qualification record](internal/mise/testdata/qualification/README.md) and code
list the exact asset, size, digest and steps to repeat the check.

Store the binary at `mise/<version>/<os>-<arch>/mise`. Download into a new 0600
temporary file in the same directory. Read at most the expected size plus one byte,
check the size and SHA-256, set mode 0700, then publish atomically. Do not replace
a destination created during the download. HTTP, read or integrity failures return
errors. Ordinary failures remove staging files so the download can be retried.

New directories use 0700. At or below storage, reject symlinks and parents that
are not directories. The binary must be a regular file. Before reuse, check that
its owner can execute it and that its group and others cannot write it. Invalid
files need inspection and removal; do not replace them silently. Keep existing
directory permissions.

Callers must trust the parent directories and run one acquisition at a time per
storage directory. `os.Root` does not protect against hostile replacement, hard
links, mounts or edits after verification. Cross-process coordination, offline
import, self-update and general cache recovery remain deferred.

The initial npm/CodeGraph check identified a candidate backend and runtime. It
did not test an AI client. That check showed that `mise exec` can fall back to PATH
even with auto-install disabled. The launch service below therefore saves and uses
an absolute command path. The qualification record describes the probe and its limits.

### Locked installation and launch — current, internal only

`internal/provision` accepts an ordered list of `mise.ToolRequirement` values. Each
contains a mise tool identifier and version request, which OpenLune passes through
without interpreting. A `LaunchSpec` adds the command name, argument list and
literal environment values.

Mise interprets selectors and versions, chooses backends, resolves dependencies,
installs tools and builds their launch environment. OpenLune does not distinguish
runtimes from packages, maintain a backend allowlist, parse semantic versions,
guess prerequisites or limit the number of runtimes. Invalid or unsupported
requests fail through mise with context about the operation. The same model covers
native executables and any number of runtimes. Runtime versions stay independent
per recipe. Mise may install additional tools it needs for installation.

Managed mise downloading is still limited to macOS arm64. Accepting broad inputs
does not mean every combination has been tested. Real tests cover Node 24.22.3,
Python 3.13.9 and npm CodeGraph 1.6.0 together, plus native jq 1.8.1 without a runtime.

The manifest and CLI do not call these services yet. Slice 3c will connect them to
review and native client launch. Initialization is still unimplemented. The
internal tool model does not add fields to the accepted manifest schema.

Creating `provision.Service` requires an absolute private storage directory and
a concrete `*mise.Client`. Create that client with
`mise.NewClient(downloader.Ensure)`. The acquisition function supplies the verified
executable only for explicit resolution or installation. Construction reads and
writes no files and makes no network requests.

Provisioning calls the concrete client directly. The package boundary separates
their responsibilities. The client's private run function lets mise's unit tests
supply command results. Provisioning tests exercise the same client with an
offline fixture executable.

`provision.Service` chooses storage locations and coordinates the workflow.
It passes tool requests and native lock data to the integration and receives
`mise.Lock` or `mise.Discovery` values. It does not construct mise command
arguments, render TOML, parse command JSON or depend on mise's directory names.

For resolution, `mise.Client` writes the caller's tool requirements as literal
TOML strings in their original order. It runs `mise lock --platform macos-arm64`
in the temporary controlled environment supplied by provisioning, without
installing tools. It keeps the nonempty `mise.lock` and every regular file beneath
`.mise/locks/`, if present. These extra dependency lock files,
called sidecars, are optional and may have any names or bytes. OpenLune preserves
them without interpreting their format, names or dependency graphs. Temporary
resolution files are removed on ordinary return.

`mise.Client.Install` restores those files, runs `mise install --locked` and rejects
changes to the native locks. It returns the discovered installations, requirement
mappings, command and environment changes. Provisioning checks those results,
inventories installed files and publishes its launch record. Before returning,
the client checks its saved configuration and locks, so provisioning does not
repeat those integration checks during fresh installation. Failed installations
may leave partial files without a launch record. Tool and package effects are not
rolled back. Inspect the installation and explicitly move or remove it before retrying.

The portable version-2 JSON `provision.Lock` records the recipe revision, pinned
mise version, platform and original recipe. It also records native files in sorted
order, with their paths, base64-encoded bytes and SHA-256 digests. Go checks this
outer structure. The mise integration checks digests and allowed native paths;
`mise.Lock` owns that validation. The mise executable validates native lock
contents and resolved versions. Requests such as tags or ranges stay unchanged;
the native lock records what they resolved to.

Lock and integrity coverage, including transitive dependencies, varies by mise
backend. OpenLune preserves that coverage without claiming full reproducibility
for every backend. Shared dependency inputs need review and trust; hashes do not
prove their origin. Callers save shared locks and publish any combined lock for
multiple servers. Older internal lock formats must be resolved again explicitly.

Each lock uses `installations/<sha256-of-encoded-lock>/` beneath caller storage.
It has private home, config, system, data, cache, state and managed directories.
The entire recipe, including launch settings, determines its identity. Identical
locks reuse the environment. Reusing selected tools across changed recipes is
not implemented.

Mise inherits none of the contributor's environment. It receives a fixed system
PATH and controlled config, global and system paths. Configuration search stops
at the environment directory after resolving symlinks. Parent `.miserc` files and
project settings are excluded. Legacy tool-version filenames are disabled.

Callers set context deadlines. Commands receive argument lists directly; OpenLune
does not evaluate shell output. Runtime-specific variables are kept as data.
Callers may supply launch environment values except for the managed `HOME`, `PATH`
and `MISE_*` variables.

After installation, OpenLune asks mise how to launch the command:

- `mise ls --json` reports installed tools, resolved versions and absolute
  installation paths. Record every installed entry in the isolated store,
  including dependencies added by mise.
- `mise where <tool>` maps each original requirement to a reported installation
  root. OpenLune does not normalize aliases or backend names.
- `mise which <command>` finds the server executable. There are no queries for
  specific interpreters, such as `which node`.
- `mise env --json` supplies the environment changes needed for those tools.

All queries use the same configuration and native locks as installation, without
tool-version arguments. Missing or invalid listings, requirements without a
matching installation, and roots outside private data storage fail clearly.

The command must be an absolute path to a regular, owner-executable file within
the recorded installations. PATH entries must be directories within those roots
or the fixed system PATH. Keep mise's PATH order and runtime variables. OpenLune
does not choose interpreters or guess executable names. Each package controls
how its launcher works; these checks do not enforce runtime selection universally.

`launch.json` is a local version-3 record, published atomically with mode 0600.
It saves the lock, absolute private environment directory, every reported tool's
version and root, and the mapping from each original requirement to its root.
It also saves the command path, environment changes from mise, declared arguments,
final environment and installed-file inventory.

The final environment combines the controlled base, checked changes from mise and
literal caller settings in sorted key order. Older launch formats fail and require
manual inspection and reinstallation. There is no automatic migration. Extracting
`mise.Client` preserves the existing version-2 lock bytes, lock identities and
version-3 launch format. Compatibility fixtures exported before the refactor check
that existing records still load and reuse their installations.

Launch and reuse check saved paths, environment and installed files. They do not
query or acquire mise, read the manifest, resolve versions, download or write files.
The mise integration provides read-only checks for its saved configuration and
lock bytes, installation metadata and environment rules. These checks do not
need a client instance or executable. Provisioning checks installation metadata
once and uses the resulting paths for both launch validation and inventory. It
checks the command and PATH against those roots and inventories each file's bytes,
type, mode and symlink
target. Roots and their parents cannot be symlinks. Relative and absolute symlinks
between recorded tool roots are allowed; escaping or dangling links fail. Shared or
overlapping roots are inventoried once.

Keep the file modes installed by mise, including writable modes. OpenLune does
not change package permissions or impose a package permission policy. The private
environment directory uses 0700. Missing, extra or edited files, including mode
and symlink changes, fail before launch. Hashing the full inventory costs work on
every launch. It detects changes since installation; it does not independently
prove package origin or provide a filesystem or network sandbox.

Full-file verification requires installed files to stay unchanged. Runtimes or
packages that write inside their installations will cause drift. OpenLune does
not guess which caches to ignore or silently repair files. Such tools need
explicit cache or output settings supported by their vendor, or a later decision
about verification policy.

The mixed-runtime test recipe explicitly sets `PYTHONDONTWRITEBYTECODE=1` and
`CODEGRAPH_NO_DOWNLOAD=1`. Production code has no special handling for either
variable. Application state outside installation directories may change normally.
These tests do not prove compatibility with every mise tool or backend, especially
those that use external installation roots or change installed files.

`Run` starts the saved absolute executable in the supplied repository root and
attaches the supplied input and output. The AI client will invoke this launcher
in 3c. OpenLune does not initialize the server or supervise it in the background.
Missing or invalid state fails with inspection and apply guidance, noting that
CLI provisioning is still pending. Launch and reuse work without managed mise.

Callers must trust the saved records, private storage and its parent directories,
and run one operation at a time. The service does not protect against concurrent
changes, hostile replacement, hard links or mounts, or guarantee that writes
survive a power loss. The [qualification evidence](internal/provision/testdata/qualification/README.md)
describes the actual mixed-runtime and native-tool checks and their limits.

## Verification practice

Use temporary repositories and fake homes, never contributor configuration.
Ordinary tests need no network, installed clients or paid model calls. Focused
tests cover invalid manifests and sources, client selection failures, rendering
and tool mappings, and create → verify → no-change workflows. They also cover
ownership conflicts, changes after confirmation, retained resources, permission
changes, partial writes and manual repair, and mise download or integrity failures.

Real mise download checks are opt-in. Before claiming runtime qualification,
record an actual client run with its version and execution context. Offline
fixtures alone do not provide that evidence.

The manual-only project in `testdata/manual/project` is copied to a temporary
directory before running the built CLI. Its walkthrough covers configuration
changes and optional client checks; its presence does not establish runtime
qualification.
