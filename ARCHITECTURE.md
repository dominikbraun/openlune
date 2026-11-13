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
  to focused services. `cli.Run` receives context, arguments, the invocation
  directory and application explicitly; its options group input, output, error
  output and interactivity.
  `OpenLune` wires concrete services; the CLI owns the command-facing interface.
- Manifest loading and validation are separate from `spec.Setup`, which holds
  client-independent settings. Resolution copies source bytes, capability lists
  and optional settings. Callers can change a resolved setup without changing the
  manifest. Specs and artifacts are used in memory; they do not define file formats.
- `client` identifies AI clients such as `copilot-cli`, rather than model vendors.
  `adapter` defines how OpenLune integrates with them. Each adapter owns its native
  formats, templates, output and discovery paths, capability mappings, setting
  checks, review information and revision. Adapters are registered explicitly,
  once each, with no default client. Adding a client changes its adapter and
  catalog, not shared workflow or encoding rules. Each adapter uses its own numeric
  revision string for the complete rendering contract, independently of the client's
  version. Increment it when that adapter's rendering contract changes.
- Adapters render specs into desired files and review information. The same input
  produces the same output. Rendering does not write files, download dependencies
  or run processes. The interface is `Definition() Definition`,
  `Compile(spec.Setup) (Compilation, error)`, and `AllowsNativePath(string) bool`.
  Adapters that edit shared JSON also implement `AllowsJSONEntry(path, object, key)`.
  Definitions list where clients discover instructions. Planning uses those paths
  to check for overlap and validates output paths.
- Planning compares desired files with existing files and recorded ownership.
  Verification checks managed state. Application uses one shared writer with path
  and content checks. Rendering a file does not grant ownership or permission to write it.
- Keep capability mapping, mise downloading, tool installation, initialization and
  file writing focused on their own tasks. Shared JSON uses entry artifacts and entry ownership, separate from whole files. A general transaction framework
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
  installation metadata checks and direct launch. The
  [provisioning contract](#locked-installation-and-launch--current)
  lists current platform limits and tested combinations.

## Validation and compatibility policy

OpenLune accepts settings it can represent faithfully through supported dependency
interfaces. It distinguishes invalid input, documented dependency limitations,
unimplemented behavior and necessary boundaries such as ownership and path
containment. Each rejection needs one of those concrete reasons. An implementation
gap describes current support; it does not establish a permanent product limit.

Missing runtime evidence alone normally produces a review disclosure. Documented
rendering may ship without runtime qualification. Qualification records what was
actually tested and bounds compatibility claims; it is not an input allowlist.
Known runtime behavior that contradicts an explicit requirement can justify a
rejection. Never silently broaden access or substitute an explicit setting.

Dependencies own their syntax and resolution rules. OpenLune validates the data
and boundaries it owns without guessing narrower dependency rules. Preserve
literal prompt text and user choices unless a concrete constraint requires
otherwise. Unrelated configuration may require a discovery disclosure without
constituting a write collision.

### Restriction review — current

The follow-up between increments 4 and 5 is implemented. Copilot agent model and
effort settings, empty Copilot tool lists, instruction overlap disclosures,
literal prompts, process environment names and client-specific native names have
offline coverage. Offline tests do not establish client runtime qualification.

These actions do not remove documented client limitations or implement deferred
features. In particular, Claude zero-tool launch behavior, faithful tool exposure,
and platform-specific provisioning need their own concrete support checks.

## CLI presentation — current

### Environment presentation — current

Configuration commands default to a resource-oriented environment tree.
`--details` exposes the full technical review, including native
diffs, local launch JSON, lock metadata and ownership changes. This flag controls
presentation only; it must not change planning, approval, rechecks, publication,
initialization decisions or exit status. `--plain` continues to control styling
and animation independently of detail level. A machine-readable JSON interface
is outside this change; the existing JSON is content within human-readable diffs.

Build the overview from typed resolved/compiled resource information and planned
actions. Do not parse generated Markdown, client JSON, disclosure strings or
opaque mise locks to reconstruct domain meaning. Preserve native display names
separately from resource IDs. Group changes by resource so internal files do not
inflate environment change counts. Report unresolved, installable, reused and
external MCP prerequisites distinctly without claiming runtime availability.
Verification must reuse its existing offline plan, rather than recompute solely
to render an overview or execute client discovery.

Keep concise notices for retained resources and discovery overlap visible by
default. Routine runtime qualification caveats remain available with details;
the default view has no generic disclaimer or details reminder. Omit inherited
model and effort fields, but keep inherited and explicit tool selections distinct.
Use configuration and prerequisite wording that does not imply client discovery
or successful server execution. If notice classification is necessary, represent
it as data supplied by its owner rather than matching English message strings.
Initializer approval must still show the command and literal arguments, declared
environment overrides, working directory, reuse/retry/rerun requirement and
material effects. Hashes, installation IDs and internal records belong in details.
Never dump inherited external environment values.

Tests must cover both detail levels, multiple resources, omitted versus empty
tools, pending work, retained resources, meaningful verification failures,
deterministic ordering, narrow terminals and terminal-control escaping. Preserve
offline plan/verify, review-time change detection and MCP protocol output.
The [implementation plan](CLI_EXPERIENCE_PLAN.md) tracks completion. Existing
full-review statements elsewhere in this document describe the technical review
that remains accessible through `--details`.

### Terminal rendering — current

`internal/cli` owns Lip Gloss v2 styles and Bubble Tea v2/Bubbles progress views.
The executable detects terminal capability, color profile and width separately
for stdout and stderr, and passes these through `cli.Options`. Prompt permission
is independent of output capability. Rendering reads no process environment or
global streams. Unknown terminal descriptions default to plain output.

Configuration commands accept `--color auto|always|never` and `--plain`. Explicit
color overrides automatic detection; plain overrides both color and animation.
The executable disables automatic color for any nonempty `NO_COLOR` value and
disables terminal presentation for `TERM=dumb`. Layout uses terminal cell widths.
Resource names use the accent style; branches and secondary labels are muted.
Added resources and checked/reused prerequisites use green, updates and pending
work use amber, unchanged items remain neutral, and failures use red. Explicit
labels retain their meaning without color. Typed actions and preparation states
select styles; presentation never infers status from English messages. Escape
each declaration span before styling it and wrap trusted spans with ANSI-aware
cell measurement.

Metadata wraps without truncation; diffs retain all changed lines. Untrusted text
is escaped before applying trusted styles. Generated bytes remain unchanged.

Apply requests may supply a synchronous observational progress callback. The
application emits paired start/completion events only for actual resolution and
installation calls, with operation, server ID, successful count, total and error.
Resolution counts recipes; installation counts unique pending environments.
Reused installations produce no events. Observers must not change workflow inputs
or execute operations. Progress does not participate in plan equality or approval.

Progress renders on stderr. A 150 ms delay avoids animation for fast operations.
The temporary Bubble Tea program reads no input, sends no input-dependent terminal
queries and installs no signal handler. It uses the command context and stops
before confirmation, diagnostics or final output. Multiple operations show a
completed-count bar, without estimating byte progress. Renderer failures fall back
to text without changing application results. Permanent status lines remain in
terminal and redirected output. `mcp run` bypasses presentation entirely.

## Manifest and sources — current

The default is `openlune/manifest.yaml`; `openlune.yaml` is illustrative, never a
fallback. The CLI uses explicit `--manifest`, then the saved manifest choice,
then that default. It does not fall back when the selected file is missing or
invalid. `--manifest` accepts another repository-relative path. The supplied
working directory is the default target root; no Git/ancestor discovery runs.
Plan, apply and verify accept `--directory <path>` or `-C <path>` after the command.
Relative directory paths resolve from the invocation directory; absolute paths
select the target directly. Parent components and directory symlinks are allowed.
The target must be an existing directory. Empty, missing and nondirectory targets
fail before client selection or state writes. The CLI passes an absolute target
root to selection and command services without changing the process working
directory. Existing canonicalization and contained-path checks still apply.

Manifest paths, saved selections, local state and native outputs use the target
root. Sources resolve relative to, and remain beneath, the manifest directory.
The target directory is not saved; later invocations must select it again.
Plan's suggested apply command preserves the directory and manifest arguments.
`mcp run` accepts the same directory options and defaults to the invocation
directory. It canonicalizes that target before reading saved launch state.
Generated client entries retain `--root <absolute-root>`; combining `--root`
with either directory option is invalid because they select the same target.
`--server` remains required: one invocation connects one saved stdio server
to the client. Combining servers would require a protocol proxy, which is not
implemented. Clients launch configured servers through separate connections.

Manifest format `"0.1"` is versioned separately from the executable. The typed YAML
loader uses `go.yaml.in/yaml/v3` with `KnownFields(true)`. It requires exactly one
document and at least one project instruction, agent, skill or MCP server.

Manifest field names use lower camel case for multiple words, such as
`nativeTools`. Client-native output fields retain each client's spelling.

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
| `agents.<id>.capabilities` | Optional list of `files.read`, `files.find`, `files.search`, `files.write`. |
| `agents.<id>.clients.<client>` | Only `copilot-cli` and `claude-code`; optional capabilities, nativeTools, model and effort. |
| `skills.<id>.source` | Required local directory containing `SKILL.md`. Metadata comes from that file. Plan/apply/verify manage each file and its owner-execute requirement. |
| `mcp.<id>` | Stable server identity; optional `name` defaults to ID. Native names must be unique within MCP declarations. |
| `mcp.<id>.transport` | Required `stdio`; other transports fail. |
| `mcp.<id>.command`, `args`, `env` | Required command, optional argument list and literal environment overrides. No shell or environment expansion. |
| `mcp.<id>.install.tools` | Optional installation with a nonempty ordered list of `{tool, version}` mise requirements. Identifiers must be unique. Mise interprets identifiers and versions. |
| `mcp.<id>.initialize` | Optional direct `{command, args, env}` initializer, run after installation and before configuration publication. See initialization below. |
| `mcp.<id>.tools` | Optional explicit server exposure names, without wildcards or duplicates. Omission exposes all advertised tools, including future additions. This grants no agent access. |

Resource IDs match `[a-z][a-z0-9]*(?:-[a-z0-9]+)*`, at most 64 ASCII characters.
Native names are separate nonblank UTF-8 strings without NUL. Loading preserves
them and checks uniqueness within each resource kind. The selected adapter checks
documented client constraints at compilation:

| Client | Agent names | MCP server names |
| --- | --- | --- |
| Copilot CLI | Display names, including spaces and Unicode; no OpenLune character allowlist or length cap. | Printable names, including spaces, Unicode and punctuation. Reject U+0000–U+001F, U+007F and `}`. No OpenLune length cap. |
| Claude Code | At most 256 Unicode characters, no leading `-` and no `:`. | Nonblank UTF-8 text without NUL, preserved as JSON keys. No OpenLune character allowlist or length cap. |

The [Copilot agent guide](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/create-custom-agents-for-cli)
recommends lowercase letters and hyphens for convenience; OpenLune does not enforce
that recommendation. The [Copilot MCP reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#mcp-server-naming)
defines server names and delegates tool-name sanitization and collision handling
to Copilot. Claude documents [agent names](https://code.claude.com/docs/en/sub-agents#frontmatter-reference)
and [MCP CLI names](https://code.claude.com/docs/en/mcp#import-servers-from-claude-desktop).
The latter restricts names added through CLI commands to letters, numbers, hyphens
and underscores. OpenLune writes `.mcp.json` entries directly and does not apply
command-only validation to that interface.
These rules have offline coverage; broad native names remain runtime-unqualified.

Agent output filenames use resource IDs, independently of native names. This
keeps display names out of filesystem paths and allows names longer than a file
component. Changing a name updates the same file. Changing an ID creates a new
artifact and retains the old artifact and ownership; it never adopts the old file.
Older outputs whose filenames used a differing native name also remain retained.
They can still be discovered by clients. Inspect and relocate obsolete profiles
and resolve their ownership manually; automatic removal remains unimplemented.

Description/model/effort strings pass a nonblank check and retain their values.
Model and effort exist only under the selected client's settings; there
are no shared equivalents or defaults from another client's block. Adapters must
preserve explicit settings or reject them, never substitute values.

Omitted capabilities inherit client defaults; `[]` requests no portable tools.
A client list replaces the shared list, while omission preserves it. Preserve
nil versus explicit empty lists and omitted versus explicit settings throughout
resolution. Without native additions, Copilot renders empty lists as `tools: []`,
separately from inherited tools. Claude rejects a final empty tool selection
because zero-tool subagents can fail to launch. Explicit native additions can supply tools alongside empty capabilities.
Copilot zero-tool runtime behavior remains unqualified.

YAML anchors, aliases, merges, scalar tags and conversion of scalars to strings
follow the library's behavior. Optional null values count as omitted. For example,
`capabilities: null` does **not** request zero tools. Required null values fail
validation. YAML tags do not execute code.

Decode errors include the manifest path and any field or line information from the
library. Validation and source errors identify the field or path involved. They do
not promise column numbers or a complete path through nested YAML fields.

Paths must be relative. Reject any `..` component, backslashes, colons or drive
syntax, an initial tilde, NUL, and file paths that become `.` after cleaning.
Skill directory sources may use `.` to select the manifest directory itself.
Normalize slash paths, repeated separators and `.` components. Use `os.Root` to keep file
access within the allowed directory.

The manifest file cannot be a symlink. Relative source and directory symlinks are
allowed when they stay within the relevant root. This includes a symlink to the
manifest directory within the repository. Once opened, that directory is the
boundary for source reads. Absolute, escaping, dangling and looping links fail.

Instruction and agent sources must be regular files containing nonblank UTF-8
text without NUL. Keep accepted bytes unchanged, including a byte order mark (BOM). A BOM alone does not
count as nonblank content.

Agent prompts and project instructions pass through unchanged, including leading
Markdown separators and frontmatter-shaped text. An agent source is the prompt
body; adapters put it after their own closed metadata block. Source text does not
override manifest settings. OpenLune does not evaluate includes, commands,
templates, environment substitutions or URLs in source text. This does not define
metadata semantics for `SKILL.md`, which has the separate contract below.

## Repository skills — current

Milestone 5a implements local declarations, metadata loading and source snapshots.
Milestone 5b implements deterministic rendering and offline plan review for both
adapters. Milestone 5c connects per-file publication, ownership, verification and
bounded rollback, including executable intent. Apply and verify never execute
skill content or an AI client. Publication does not install prerequisites or
establish client discovery; runtime evidence is recorded separately below.

### Declaration and metadata — current

```yaml
version: "0.1"
skills:
  review-workflow:
    source: skills/review
```

The manifest owns the stable resource ID and source-directory path. IDs use the
existing resource-ID grammar in a separate skills namespace. Sources resolve
relative to the manifest directory using the existing path and containment rules.
Unlike a file source, `source: .` selects that whole directory, including the
manifest and any other regular files inside it; no implicit exclusions apply.
Planning rejects a source directory that contains a generated file or ownership
state, after resolving source and manifest-directory symlinks. Publishing there
would change the next source snapshot and prevent unchanged repeat apply. This
is an OpenLune publication boundary; `source: .` remains valid when its manifest
directory is separate from generated outputs. No source files are excluded to
work around overlap.

Neither the ID nor the source directory supplies a default native name. The
manifest accepts no skill metadata overrides or `clients` block.

The directory must contain a regular `SKILL.md` file at its root. That file owns
the native metadata and body. Its first line must be `---`, followed by one YAML
mapping and a closing `---` line. LF and CRLF are accepted, including a closing
delimiter at EOF. Leading blank lines and a BOM before the opening delimiter fail
because they prevent consistent native frontmatter recognition. The whole file
must be UTF-8 without NUL. The body may be empty; supporting files need not be text.

The implemented frontmatter fields are:

| Field | Meaning |
| --- | --- |
| `name` | Required nonblank native name, independent of the resource ID and source-directory name. Duplicate native names across declared skills fail. |
| `description` | Required nonblank text describing the skill and when to use it. |
| `license` | Optional descriptive string. It does not validate a license or load another file. |
| `compatibility` | Optional descriptive prerequisites. OpenLune does not install or enforce them. |
| `metadata` | Optional map of string keys to string values for descriptive data. |

Decoded strings must be UTF-8 without NUL. The loader preserves their values and
delegates YAML scalar conversion, aliases and merges to `go.yaml.in/yaml/v3`, as
with the manifest. Optional nulls mean omitted. Explicit empty strings/maps remain
distinct from omission. Duplicate keys, malformed metadata, unknown fields and
wrong collection types fail. Frontmatter fields that change invocation, grant
tools, choose execution contexts, configure hooks or set client-specific behavior
are unimplemented and rejected, even when false or empty. This is an implementation
gap, not a claim that either client forbids them. `allowed-tools` is not an agent
grant or MCP exposure declaration, and OpenLune must not silently strip it.

`spec.Skill` holds typed metadata and `SkillSource`. The snapshot includes the
complete original `SKILL.md`, including frontmatter, comments, line endings and
body. Native rendering preserves these bytes rather than reconstructing
frontmatter or wrapping it as an agent prompt. OpenLune never expands substitutions,
resolves Markdown links, fetches URLs or evaluates commands in any source file.
Clients can interpret that content later according to their native semantics.

The shared loader checks text and declaration validity. Adapters own documented
client name/length constraints and other native limits, implemented in 5b.
The loader does not impose the Agent Skills standard's
name grammar on every client or require the source basename to match `name`.

### Source-tree snapshot — current

Open the selected directory through the manifest's `os.Root`, then use a new
`os.Root` at that directory for all entries. A relative source-directory alias
may stay within the manifest directory. Links inside a skill must stay within
that skill, even if a sibling target would remain inside the manifest directory.
Absolute, escaping, dangling and looping links fail. Directory cycles fail too.
Independent contained aliases are allowed.

Read every regular file recursively, including hidden files, nested Markdown,
binary assets and empty files. Do not filter names by extension or interpret
supporting files. Reject special files rather than opening devices or pipes.
Entry paths must obey the existing portable relative-path rules. Preserve each
logical slash path and its exact bytes. Sort the complete file list by path.
Contained links become independent file copies at their logical paths; the
snapshot does not retain link identities or produce native symlinks. Empty
directories are omitted because they produce no file artifact.

Each `SkillFile` records whether the owner's execute bit is set. Other permission
bits, timestamps, ownership and extended attributes are not copied. This captures
script execution intent without copying writable or special permission bits.
Loading and resolving execute nothing and write no files. Every resolution copies
maps, optional pointers, file lists and each byte slice, independently of earlier
resolutions and later filesystem edits. Loading is not an atomic filesystem
snapshot; the existing concurrent-edit and trusted-directory limits still apply.

### Native rendering and review — current

Use `.github/skills/<resource-id>/` for Copilot CLI and
`.claude/skills/<resource-id>/` for Claude Code. The root file is `SKILL.md`.
Keep the resource ID in the directory path and native `name` in frontmatter.
The client guides allow these to differ. Changing a native name will update the
same owned file; changing the ID will create new paths and retain the old ones.
Claude also allows invocation through the directory name, so review shows
that additional ID-based command name. Do not claim discovery isolation: Copilot
also discovers `.claude/skills/`, and other skill locations or client settings
can shadow or disable a declaration.

Each file is a separate desired artifact identified by the skill's resource ID
and relative output path. Rendering a skill does not own its directory or
authorize writes to unrelated files. `artifact.File.Executable` carries the explicit
owner-execute requirement for each skill file; nil retains the existing policy
for other files. `SkillAdapter.AllowsSkillFile` checks the output path against its
resource ID. Planning checks every destination and ownership claim before review.

Compilation copies metadata, mappings, invocation names and file bytes. Adapters
sort resource IDs and relative file paths and never read or write files or run
processes. Exact duplicate file paths and file/directory overlaps fail as invalid
inputs. Unsafe or non-UTF-8 output paths fail the native file boundary. Native
names remain separate from filesystem paths and must be unique among skills.

The Copilot adapter checks its documented leading letter/number, permitted name
characters, 64-character name limit and 1024-character description limit. It
does not impose the portable standard's lowercase-only convention. Claude checks
documented command-name characters and spacing, the 500-character compatibility
limit, the reserved `synced` directory and `anthropic-skills` namespace. It also
rejects exact collisions between one declared skill's native name and another's
directory invocation alias, since both commands cannot identify the requested
skills. OpenLune does not reproduce the client's wider name normalization or
external discovery precedence.

Claude descriptions longer than its 1536-character listing limit remain accepted
and complete, with a truncation disclosure. A `.claude-plugin/plugin.json` inside
a Claude skill changes it into a plugin; that behavior is unimplemented and fails
explicitly rather than introducing undeclared agents, hooks or MCP configuration.
The same file remains an ordinary supporting asset for the Copilot skill adapter.

Review uses typed `SkillCompilation` metadata, invocation names and source/output
mappings. The compact tree shows native names, descriptions, commands and inherited
behavior. Details show all metadata, file mappings, new-file 0644/0755 modes,
owner-execute requirements for updates and
client-specific disclosures. Text diffs preserve authored content. Binary files
show byte counts and SHA-256 values rather than a lossy text diff. Source additions,
removals, bytes and executable intent participate in reviewed-plan equality.
Retargeting a symlink to identical bytes and executable intent does not change the
resolved snapshot. Plan checks both bytes and the tracked owner-execute bit under
the existing ownership rules, including retained files and shared-client agreement.

### Publication and ownership — current

Create skill files as 0644 or 0755 according to their explicit executable intent.
Updates change the owner's execute bit and preserve other existing permission
bits. For example, updating a 0755 file to non-executable intent yields 0655,
not a reset to 0644. Other permission changes are not skill drift and do not cause
an unchanged apply to rewrite files. Instruction, agent and private-file permission
behavior remains unchanged.

Ownership version 2 adds an optional `Executable` boolean to each file record.
Every skill claim requires that field, including explicit false. Other resource
kinds and JSON entries require omission. Existing version-2 records without it
remain valid for their original resource kinds, with no migration write. The
stored SHA-256 remains the hash of file bytes; executable intent is separate data.
Resource IDs must agree with the native directory through the selected adapter.

`state.Workspace.ReadExecutable` observes a skill's owner-execute bit in an
optional `Snapshot.Executable` value. Ordinary reads omit it. Snapshot equality
and review checks compare it only when captured. `ReplaceFile` accepts the desired
snapshot and publishes bytes and executable intent together through the existing
same-directory atomic replacement. The existing `Replace` interface keeps its
ordinary permission-preservation policy. Neither operation executes the file.

Shared files require agreement on content and presence/value of executable intent.
Retained shared claims preserve both applied requirements. The production adapters
currently use distinct native directories, while workflow tests also exercise
shared skill outputs with test adapters. Applying one client leaves other clients'
private outputs and local edits alone. No directory is adopted or owned as a unit.

Returned publication failures undo completed configuration writes before ownership
commits, under the existing bounded rollback contract. An existing skill file
regains its prior bytes and tracked owner-execute bit while preserving unrelated
current permissions. Detected edits to published bytes or the owner-execute bit
prevent that file's rollback and require manual repair. New files are removed only
while their contents and full published permissions still match. Created directories
remain, and abrupt termination still has no automatic recovery.

Apply and verify must never execute skill scripts. Removed files and skills retain
their outputs and claims under the existing ownership policy. Review must explain
that retained files may still affect discovery or execution. There is no automatic
deletion, adoption, directory takeover, claim release, remote installation or skill
dependency management in increment 5.

### Dependency references and evidence

Reviewed on 2026-11-13 using the current official documentation:

- [Copilot CLI skills reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#skills-reference)
  documents native metadata, name/description limits and discovery precedence.
  It permits broader names than the portable standard, with a 64-character name
  limit and 1024-character description limit.
- [Copilot CLI skill guide](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills)
  describes supporting files and scripts. Matching the directory to the native
  name is typical, not required by that guide.
- [Claude Code skills](https://code.claude.com/docs/en/skills)
  documents project discovery, command names, frontmatter, supporting files and
  native content substitutions. It allows defaults that OpenLune's shared contract
  does not use. Names cannot contain control characters, direction-changing text,
  private-use/unassigned characters, angle brackets or irregular whitespace.
  Its description listing can truncate text. The adapter must report that limit;
  truncation is not an OpenLune input-length rejection.
- [Agent Skills specification](https://agentskills.io/specification)
  defines the descriptive fields and supporting-file layout. Its portable naming
  convention does not override a client's broader documented interface.

These are documentation checks, not version-qualified client execution evidence.
5a has offline loading/resolution coverage. The
[5b fixtures](internal/adapter/testdata/skills/README.md) attribute native rendering
to the Copilot CLI 1.0.107 and Claude Code 2.1.318 release references, while noting
that live documentation can describe newer behavior. Tests cover literal source
bytes, supporting files, executable intent, client limits, collisions, independent
copies and offline review. The [5c qualification record](internal/adapter/testdata/skills/qualification/README.md)
records successful Copilot CLI 1.0.83 discovery and body loading through the native
skill tool on macOS arm64 with a fake home and local model stub. Repeat apply and
verify made zero writes. This qualifies only the `repository-notes` example in that
context, not the newer rendering reference version, automatic selection, broad
names or supporting-script execution. Claude was unavailable and remains runtime-
unqualified. Both clients have offline publication and ownership workflow coverage.

## Selection, rendering and capability mapping — current

Resolve the client from explicit `--client`, saved repository choice, then an
interactive prompt. Without a choice/prompt, fail with actionable guidance. Never
select silently from installed clients. Resolve the manifest from explicit
`--manifest`, the saved path, then `openlune/manifest.yaml`. The two choices form
one checkout-wide pair. Overriding only the client preserves a valid saved
manifest path, and overriding only the manifest preserves the client. This is
separate from each client's last-applied manifest in ownership metadata.

Plan/apply save explicit or interactive choices together before running the
command. Selection checks and normalizes the path using the manifest loader's
path rules without reading the manifest. Saving does not imply the manifest
loads successfully or approve an apply. Verify resolves the same choices without
prompting or saving, including when flags override them. Persistence/cancellation
errors propagate; reusing saved choices does not rewrite them. An explicit
`--manifest openlune/manifest.yaml` resets the saved path to the default.

Cancellation returns from selection and confirmation prompts without waiting for
an answer. Prompt readers interrupt file input without closing the caller's file
and retain buffered answers across prompts. A caller supplying another kind of
reader must unblock any pending read after cancellation before reusing the input.

New `.openlune/selection.json` files contain
`{"version":2,"client":"copilot-cli","manifest":"openlune/manifest.yaml"}`.
Require a known client and a nonempty UTF-8 manifest path without NUL. The
selection resolver validates path semantics before use. Unknown fields and
trailing values fail. Version-1 client-only files remain readable and use the
default manifest without a migration write. An explicit plan/apply choice saves
version 2. Missing state means no choice. Malformed state fails unless an
explicit `--client` replaces it; when the old pair cannot be decoded, use the
explicit manifest or default path. Replacement still checks state-file paths
and never confers ownership. Library plan/apply/verify requests keep their
explicit manifest inputs; saved-default resolution belongs to the CLI.

| Client | Project instructions | Agents | Explicit settings |
| --- | --- | --- | --- |
| Copilot CLI | `.github/copilot-instructions.md` | `.github/agents/<id>.agent.md` | Native model requests; effort `low`, `medium`, `high`, `xhigh`, `max`. |
| Claude Code | `CLAUDE.md` | `.claude/agents/<id>.md` | Native model identifiers; effort `low`, `medium`, `high`, `xhigh`, `max`. |

Both adapters preserve nonblank UTF-8 model requests without NUL as literal
metadata values. OpenLune does not impose a model identifier character grammar.
Claude's [subagent model field](https://code.claude.com/docs/en/sub-agents#choose-a-model)
accepts the same values as `--model`. Its
[model configuration](https://code.claude.com/docs/en/model-config#add-a-custom-model-option)
supports custom IDs accepted by the selected API endpoint. Alias resolution,
context suffixes, provider availability and endpoint validation belong to Claude.
These sources were reviewed on 2026-11-13; broader model requests have offline
rendering coverage, not runtime qualification.

Copilot renders client-specific `model` as native `model` and `effort` as native
`reasoning-effort`. Omitted settings omit their native fields and inherit client
defaults. Model requests are nonblank UTF-8 without NUL and are preserved verbatim;
OpenLune does not maintain a model catalog, resolve provider identifiers or check
account availability. Effort accepts the documented levels above without guessing
which combinations a model or account supports.

The [CLI reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#custom-agents-reference)
describes native overrides and fallback. Invocation options, per-call values and
`subagents` settings can override authored requests. Unsupported or unavailable
requests can fall back to session values. OpenLune does not set `model-policy` or
promise that rendering pins runtime behavior. Plans show each configured or
inherited setting and disclose these execution limits.

The reference spells effort `reasoningEffort`, but the
[frontmatter spelling report](https://github.com/github/copilot-cli/issues/4963)
records that `reasoning-effort` worked while camelCase did not in CLI 1.0.88.
OpenLune uses the hyphenated Markdown field, also shown in the
[feature discussion](https://github.com/github/copilot-cli/issues/2904).
These sources were reviewed on 2026-11-12. The spelling choice and model/effort
rendering have offline coverage, not an OpenLune runtime qualification claim.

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

Increment 6a adds `files.write`: select the client's native file creation and
modification tools as one family. Copilot maps it to `edit`; Claude maps it to
`Edit`, `Write`, and `NotebookEdit`, in that order after Read/Glob/Grep.
Edit replaces text, Write creates or overwrites files, and NotebookEdit changes
notebook cells. Copilot's alias groups editing tools rather than isolating these
operations. This family does not promise arbitrary binary editing, deletion,
renaming, or notebook execution. A portable command-execution capability remains unimplemented; explicit native
requests can select a client's command tool.

These are tool selections, not write-only information controls. Editing results
can reveal existing content. Claude can require prior reads for existing files;
OpenLune accepts `files.write` alone without adding Read or shell access.
Request `files.read` explicitly when needed. Read prerequisites, native approvals,
path rules and format restrictions still apply. Omission, empty lists and client
replacement keep their existing meanings. No create-only or edit-only capability
is introduced because the portable family deliberately includes both.

Mappings follow the [Copilot tool aliases](https://docs.github.com/en/copilot/reference/custom-agents-configuration#tools)
and [Claude tools reference](https://code.claude.com/docs/en/tools-reference),
reviewed on 2026-11-13. This is documentation evidence, not a runtime check or a
new version qualification. The existing version-attributed fixtures remain
unchanged. Detailed review includes native tools and file-change limitations.

Increment 6c accepts `agents.<id>.clients.<client>.nativeTools`, an optional
list of native tool requests. There is no shared native-tool field. Resolution
copies only the selected client's list and preserves omitted versus empty values.
Omitted, null and empty lists add nothing; they do not clear portable capabilities.
A nonempty list requires explicit effective capabilities, including `[]` for
native-only access. Both clients express tool selection as an allowlist; there
is no faithful inherit-plus-additions representation. Reject that combination
instead of guessing defaults or replacing inheritance silently.

Portable mappings retain their exact-grant checks. Explicit native requests may
grant abilities outside those mappings; they are deliberate client-specific
access, not portable capabilities. Resolve portable tools first in adapter order,
then append native requests in declaration order. Deduplicate identical names
across both groups using exact string comparison. Distinct spellings stay
unchanged even when the client treats them as aliases. Do not interpret aliases
or permission specifiers to infer equivalence. Review keeps the original native
requests separately from the final emitted list.

Requests must be nonblank UTF-8 without NUL. No catalog of tested tools limits
accepted names. Preserve native selectors such as Claude's `Agent(worker)`.
This route targets client tools, not MCP grants: reject Copilot slash-qualified
names and Claude's `mcp__` namespace. Reject standalone `*` (all tools),
which would replace explicit selection rather than add a named native tool. These are OpenLune boundaries,
not claims that the clients cannot express them. MCP access remains deferred.
Native strings are encoded as literal YAML list items without evaluation.

Claude's zero-tool rejection applies to the final selection, so an empty
capability list plus native requests is accepted. Tool existence, availability
and effective enforcement remain client-owned. Copilot ignores unknown names;
Claude filters tools by context and may refuse an empty resolved pool. Review
discloses these limits rather than claiming each request grants a working tool.
OpenLune does not launch clients, discover tools, or change permissions.

The [Copilot configuration reference](https://docs.github.com/en/copilot/reference/custom-agents-configuration)
and [Claude subagent reference](https://code.claude.com/docs/en/sub-agents)
were reviewed on 2026-11-13 for this contract. Offline tests establish encoding
and composition only; no additional client runtime qualification is claimed.

Each adapter defines inheritance, empty-list behavior and how it handles tools
or workflow features added by the client. Show those additions during review.
Reject execution contexts where they contradict explicit restrictions. A tool
allowlist does not define a universal sandbox, filesystem boundary or approval
policy. Shell access can bypass an otherwise read-only tool selection.

Instruction and agent renderers follow documentation, but their **runtime behavior
has not been verified**. The [compatibility evidence](internal/adapter/testdata/compatibility/README.md)
records sources and limits for Copilot CLI 1.0.107 and Claude Code 2.1.318.
MCP has separate, resource-scoped runtime evidence described below. It does not
qualify instructions, agents, model or effort behavior.

Actual discovery, available tools, model and effort behavior, and zero-tool launch
need checks for each client version and execution context. Putting files in the
expected location or passing `verify` does not establish those behaviors.

## Plan, apply, verify and ownership — current

Commands accept `--manifest` and `--client`. Noninteractive apply requires `--yes`.
Plan's suggested apply command includes a shell-quoted custom manifest path to
make the selected input explicit, although the CLI also remembers it. Paths
containing nonprinting characters receive textual guidance to reuse the same `--manifest`
argument, because terminal escaping would change a copyable command.
Plan works offline and runs no package or initialization code. Computing a plan
does not change state, though the command may save local client and manifest
choices. The preview shows configuration changes, mappings, settings, retained resources and
limits. Escape terminal controls in previews without changing generated source bytes.

Apply computes a fresh plan, asks for confirmation (or uses `--yes`), then
recomputes it. If the reviewed result changed, stop and require another apply.
Unresolved MCP recipes add preparation and a second review, described below.
Refusal/EOF publishes no native files, although selection may have been saved.
`--yes` never bypasses conflicts. Verify checks managed file consistency without
writes or client execution. No saved executable plans, persisted approval or
repository inode binding is used.

`.openlune/ownership.json` version 2 owns generated artifacts independently of
client selection. Each record contains one path and content hash. JSON-entry
records also contain `Object` and `Key`. Skill file records additionally contain
the owner-execute `Executable` boolean. A `Claims` map associates each client
using the artifact with its resource identity. `Clients` records the canonical,
repository-relative manifest path last applied for each client. One file or JSON
entry is recorded once, even when several clients use it.

Each apply targets one client. Its private outputs can coexist with those of
other clients and are updated independently. Planning checks only the selected
client's claimed artifacts and any new artifacts it wants to share. It preserves
other clients' private records and outputs, including local edits. Verify for a
client checks its private and shared artifacts, including retained declarations.

A client can add a claim to an already managed output when its desired content
agrees with every existing user's current requirements. Planning loads each such
client's saved manifest and compiles its output offline. Whole files must agree
byte for byte and on tracked executable intent. JSON entries must agree after deterministic JSON encoding. Before
updating a shared output, all users must agree on the new content. Missing or
invalid participating manifests, incompatible native formats and resource identity
changes fail with context. Other clients' private outputs are not published by
that apply. Shared users and their manifest paths are named in the review.

Adding a claim without changing native bytes still requires confirmation and
publication of ownership. Verify reports unrecorded client usage. Unchanged
applies rewrite neither native files nor ownership. Only a skill's tracked
owner-execute bit counts as permission drift or ownership. Other permission
changes do not. Apply fails for:

- Unmanaged destinations, even when their bytes match.
- Missing or locally edited artifacts used by the selected client.
- A changed resource ID within an existing client's claim.
- Invalid ownership, overlapping whole-file/entry records, or conflicting shared contents.

Removed declarations retain their output and client claims. A retained shared
claim whose declaration no longer renders that artifact preserves its applied
content and tracked executable intent; it cannot authorize another client to
change those requirements. There is no
client removal, claim-release, automatic deletion, or adoption workflow yet.

Version-1 single-client ownership is read without adopting files. Apply for the
original owning client upgrades it to version 2, recording the supplied manifest
path and preserving every resource, path and hash. The original manifest must be
supplied with `--manifest` when it was not the default. Plan and verify never
publish the upgrade. Switching directly from version 1 fails with guidance to
apply for the original client first, because version 1 did not save its manifest
location. Old permission metadata is ignored during this upgrade. Invalid or
locally edited legacy outputs still block apply.

Discovery paths shared with the selected adapter are not other-client overlaps.
Other clients' instructions may coexist and are disclosed during review regardless
of ownership. Discovery inspects presence without reading instruction contents.
Final symlinks count as present, even when dangling or pointing outside the
repository. Parent traversal stays within the repository; paths that cannot be
inspected produce a disclosure. Unrelated discovery does not authorize a write
or add writer snapshots. Unmanaged destinations
and locally changed managed outputs still fail the normal collision checks.
Multiple clients in a checkout do not guarantee discovery isolation or
identical effective instructions and tools. No client is executed to check this.

Commit manifest/source/lock inputs rather than generated outputs: a fresh clone
cannot adopt committed generated files. Lost state never authorizes takeover.
Users must explicitly relocate/remove conflicting native configuration before
replanning; no adoption or overwrite mode exists. Shared JSON merges only new or
previously owned entries. A collision blocks apply even when the entry matches.

JSON ownership hashes each entry after decoding and deterministic encoding. Key
order and whitespace do not count as drift. Changes inside an owned entry do.
The document must be a JSON object, with an object-valued `mcpServers` member
when present. Duplicate members at any level, malformed JSON and trailing values
fail. Whole-file and entry ownership cannot overlap. Copilot bare top-level server
maps need explicit conversion to the wrapped format before apply.

Publishing JSON may reformat the document, but preserves unrelated values, server
entries and exact JSON numbers. An unchanged entry leaves the document bytes and
modification time untouched. Removed entries remain owned and are checked for
drift. The shared writer checks the entire observed document before replacement,
so unrelated changes during review require replanning too.

The shared writer accesses repository-relative paths through `os.Root`. It rejects
symlinks in path components and targets that are not regular files. It checks the
observed contents, then atomically publishes a temporary file from the same directory.
Selection uses this writer too.

New private directories use 0700, private files use 0600, and native files use 0644
or 0755 for an executable skill file. Updates preserve current permissions except
for a skill's explicit owner-execute requirement. Ordinary failures remove
temporary files; abrupt termination may leave them behind. The writer does not
sync the filesystem or guarantee that writes survive a power loss.

Run one apply at a time per checkout; there is no process lock. Files are written
one at a time, with ownership last. Before publishing anything, application builds
an in-memory list of changed shared-lock and configuration files and encodes any
ownership update. A returned publication error or cancellation before ownership succeeds
undoes completed writes in reverse order, even when the request is canceled.
Successful ownership publication ends rollback. A shared-lock-only update needs
no ownership write and completes when its publication succeeds.

Rollback restores prior file contents only while the entire published file still
matches, including unrelated values in shared JSON. Restored files preserve current
permissions, including setuid, setgid and sticky bits, except that a skill regains
its prior tracked owner-execute bit. New files are removed only
while their published contents and permissions match. Detected edits or unsafe
paths prevent that file's cleanup. Cleanup continues for the remaining files.
Errors retain the original cause, report restored or removed files as a count,
and identify paths needing manual
repair. The apply result still counts completed configuration writes, including
those later undone. Shared-lock writes do not contribute to that count.

Rollback leaves created directories, installed packages, initializer effects and
preparation records. Selection is outside configuration publication too. Each
file is atomic, but the group is not. There is no durable completion log,
automatic retry or crash recovery. Abrupt termination and failed cleanup can leave
partial output with old or missing ownership.

After successful cleanup, address the original failure and plan again. When
cleanup fails or the process terminates abruptly, compare remaining outputs with
the manifest and previous configuration before retrying. Preserve user edits,
restore previously owned content or move new unowned outputs, then plan again.
Never delete ownership to bypass conflicts. Legacy `transaction.json` blocks apply
until resolved manually. Legacy writer lock files are ignored.

Path checks do not protect against hard links, mounts or hostile directory
replacement during an operation. Loading does not capture all inputs at one
instant. Concurrent edits or applies, and interrupted operations, may require
manual repair. Add journals, records proving publication or extensive crash and
race handling only when a concrete product need calls for them.

## MCP workflow — current

`internal/mcp` maps declarations to independent provisioning recipes, combines
portable locks and saves launch bindings. Adapters own native entry formats.
Planning reads local locks, external prerequisites and saved installation metadata.
It never acquires mise, contacts registries or executes package or client code.
Each distinct managed environment is inspected once per plan. Inspection results
are not cached between plans or commands.

Each client receives one entry under `mcpServers` in the repository's `.mcp.json`.
Copilot renders `type: local` and either the exact requested tools or `tools: ["*"]`
for inherited exposure. An explicit empty list renders `tools: []` to request no
server tools. Empty exposure remains runtime-unqualified and is disclosed in review.
Claude renders `type: stdio`. It rejects any explicit `tools` list because its MCP
format has no supported per-server exposure allowlist. It never silently broadens
an explicit request. Agent MCP references remain unimplemented.

Every native entry invokes the absolute OpenLune executable with
`mcp run --root <absolute-root> --server <resource-id>`. Planning requires an
existing regular, owner-executable launcher. Use an installed or durably built
binary; a temporary `go run` executable is not a durable client launcher. Native
launcher/root paths containing `${` fail rather than undergo client interpolation.
Server arguments and environment values live in local saved state, so native
client interpolation cannot change their literal meaning.

Without `install`, planning resolves the external command from the apply process
environment overlaid with the server's literal `env`, using its effective PATH
or a declared absolute path. Relative executable paths fail. Empty or relative
components in a nonempty PATH use the canonical repository working directory.
An unset or completely empty PATH searches no directories. Absolute commands
bypass PATH. Server and initializer lookup share `internal/externalcommand`;
initializer lookup additionally overlays `initialize.env`. Missing or
nonexecutable prerequisites fail with server context. Apply saves that absolute
path, arguments and environment overrides. Launch checks that executable again,
inherits the client's environment and applies literal overrides. OpenLune does
not install or inventory user-managed executables, freeze their dependencies or
promise that PATH-based interpreters inside their scripts stay unchanged.

With `install`, each ordered `{tool, version}` list passes to mise unchanged.
There are no production package/runtime lists, inferred prerequisites or limits on
the number of runtimes. `install.package`, `requires` and `options` proposals are
not accepted. Managed launch keeps the controlled environment and installation
path checks described below. Managed provisioning remains limited to macOS arm64.

The CLI stores managed mise and installations in repository-local
`.openlune/provision/`, using the canonical absolute repository path. It creates
no personal mise configuration. Native files and local workflow paths reject
symlinks. Contained manifest directory aliases remain supported: shared lock reads
and publication use the canonical contained repository path.

The version-1 shared `openlune.lock` beside the selected manifest contains a
`servers` map of server IDs to portable version-2 `provision.Lock` values. Each
server keeps its own recipe, platform, pinned mise version and opaque native
locks, including embedded sidecar bytes and hashes. OpenLune does not parse native
lock semantics or infer transitive coverage. Removed server locks stay. A matching
recipe reuses its lock even when the version request is a moving tag or range.
A missing or stale recipe is unresolved; malformed or unsupported lock state fails.
A separate lock/refresh command is not implemented.

Apply proceeds as follows:

1. Compute the offline plan, checking native collisions and local edits. Review
   declarations, external prerequisites and any proposed resolution effects.
2. Recompute after confirmation. Resolve unresolved recipes with a ten-minute
   deadline per server. Resolution may acquire mise and registry data. Concrete
   locks are kept in memory, without installing tools or publishing configuration.
3. Review the concrete locks and native output, then recompute again. `--yes`
   approves both reviews. Refusal leaves preparation effects but publishes no lock
   or native configuration.
4. Install locked environments with a ten-minute deadline each. Identical locks
   share one environment. Valid existing environments require no mise acquisition,
   installation or writes. Invalid saved metadata or launch paths need manual inspection.
5. Recompute after installation. Only readiness and newly available initializer
   inputs may have changed. Prepare pending managed initializer commands and
   review their concrete inputs. Run required initialization with explicit
   retry/rerun decisions, then recheck all reviewed inputs and successful attempts.
6. Publish a changed shared lock, local launch state and native configuration,
   then ownership. Each file is atomic; these writes are not one transaction.

A failed install can leave partial package files and completed installations.
Initialization failure also keeps command lookup metadata and initializer effects,
but prevents new configuration publication.
Returned publication failures attempt to restore the prior shared lock and
configuration using the bounded rollback described above. Failed cleanup or abrupt
termination can leave partial publication and require manual repair. There is no
implicit adoption or crash recovery. Installation and initializer effects remain.

`.openlune/mcp.json` version 1 binds the canonical repository root and resource
IDs to either managed launch-record paths or external launch settings. Each
binding also saves its optional initialization declaration for agreement checks.
Configuration status compares the encoded binding, so omitted and empty argument
lists or environment maps have the same status, including initializer settings.
Empty argument values and declared variables with empty values remain significant.
Bindings, locks and native entries for removed servers are retained. Updating a
resource updates its binding, including retained native names that refer to that ID.
Changing repository location requires inspecting the saved state and reapplying;
there is no automatic relocation or migration.

The launch map is shared by participating clients and merges their server IDs.
It is owned as one whole file with a singleton `mcp-launch` claim for each user.
Different IDs can coexist. Clients using the same ID must agree on the saved
binding, even when their native server names differ. Managed recipe inputs must
also agree before preparation. Initialization declarations must agree across
shared users before shared state changes. Shared launch-map checks use
the prospective merged map, so one client's new bindings can be added while the
other clients' bindings stay intact, including clients with no active MCP
declarations. Each retained binding stays protected without freezing unrelated
server IDs. Unresolved bindings exist only in in-memory
previews; saved launch state and `mcp run` reject them. Locks remain independent
per manifest. When clients share a lock path, agreement checks use the concrete
locks proposed by the current apply.

An unresolved replacement recipe keeps its applied launch binding in the first
preview. Concrete resolution determines the proposed replacement. Agreement is
checked again before installation and publication; the old binding is never
treated as proof that the unresolved recipe is installed or ready to publish.

Retained native entries keep their server-ID claims. A prospective launch map
cannot change a binding for another client's retained server merely because that
server is absent from its current manifest. Restore the declaration and align
requirements before changing a retained shared binding.

Current Copilot and Claude entries use different native `type` values. The same
`.mcp.json#/mcpServers/<name>` entry therefore conflicts between these adapters.
Use distinct server names in separate manifests for coexistence. Different native
formats are never silently substituted or broadened to make sharing succeed.


`mcp run` reads only saved local state, validates paths and starts the selected
server in the saved repository root. Managed launch checks the saved environment,
installation roots and absolute command. It never reads the manifest, resolves, downloads or
initializes, and cannot fall back to an unrelated PATH executable. Missing or
invalid state fails with apply/inspection guidance. Stdout belongs to the MCP
protocol; diagnostics use stderr. The AI client owns server startup and lifecycle.
OpenLune does not run the AI client or supervise a background service. Interrupt
and termination signals cancel the launched command.

Verify reads managed state and reports unresolved recipes or absent declared
installations. Existing declared installations undergo the saved metadata and
launch-path checks. Initialization requirements and pending command lookups are
reported offline. Installed file contents are not audited.
It also checks retained ownership records for native entries and saved launch
metadata. It does not execute clients, repair installations or qualify discovery.
Unused retained installations have no garbage collection or separate audit command.

The [3c qualification evidence](internal/cli/testdata/qualification/README.md)
records actual Copilot MCP discovery, managed launch, explicit tool exposure and
unchanged repeat apply on macOS arm64. Claude MCP rendering is documentation-backed
and offline-tested only. Client trust, approvals, other configuration and invocation
overrides can change effective availability. HTTP, credentials and agent MCP
access remain unimplemented. Initialization has separate execution evidence below.

## Initialization — current

Installation and initialization are separate declarations. `internal/initialization`
implements data validation, attempt encoding, input matching and execution.
Matching and encoding read and write no files. `internal/mcp` prepares initialization
previews, and apply executes approved work before publishing configuration. Plan
and verify read local state without executing commands or acquiring mise.

The product brief defines [subtasks 4a–4c](PROJECT_BRIEF.md#increment-4-milestones)
and the increment's completion gate. The implemented schema, command lookup and
execution contracts follow.

### 4a. Initialization contract and attempts — current

#### Declaration and execution context

The manifest accepts one optional initialization command per MCP server:

```yaml
mcp:
  repository-index:
    transport: stdio
    command: indexer
    args: [serve]
    initialize:
      command: indexer
      args: [init, --path, .]
      env:
        INDEX_MODE: full
```

`initialize.command` is required and nonblank. `args` is an optional ordered list;
`env` is an optional map of literal overrides. Empty strings in arguments and
environment values are preserved. Omitted and explicitly empty lists/maps have
the same behavior here. Omitted or null `initialize` means no initializer;
`initialize: {}` fails for a missing command. Unknown fields fail under the strict
loader. There is no implicit
shell, interpolation, inherited server argument list, configurable working
directory, sequence of commands or output-directory success heuristic. A user
can explicitly invoke an installed shell with arguments when needed.

Run from the canonical repository root after installation and before publishing
new shared locks, MCP launch bindings or native configuration. Select the
initializer's command independently from the server's launch command:

- With `install`, the command must be an executable name. The mise integration
  queries `mise which <command>` using the installed configuration and unchanged
  locks. Apply the existing provisioning checks to the reported executable and
  installation roots. Do not search the contributor's PATH or guess a launcher.
  Start with the checked managed environment from mise, overlay the server's
  `env`, then `initialize.env`. Both override maps follow mise's existing reserved
  `HOME`, `PATH` and `MISE_*` rules. Do not inherit the apply process environment.
- Without `install`, accept an executable name or absolute path, as for external
  MCP launch. Start with the apply process environment, overlay the server's `env`,
  then `initialize.env`. Look up the command in this effective PATH. Resolve empty
  or relative components in a nonempty PATH against the repository working
  directory. An unset or completely empty PATH searches no directories. Save the
  selected absolute path for review and check that it is a regular owner-executable file before
  execution. Absolute commands do not require PATH lookup. Dependencies and
  interpreters of external commands remain user managed.

Planning assembles external inputs directly and reads saved managed command
lookups. Apply prepares missing managed lookups after installation and reviews
their concrete results before execution. The executor consumes the selected
absolute executable and complete effective environment supplied in `Inputs`.
It does not query mise, search PATH, install tools or inherit additional values.

#### Identity and matching

One saved `initialization.Attempt` belongs to each stable MCP resource ID at
`.openlune/initialization/<server-id>.json`, regardless of selected client,
native server name or manifest path. IDs use the existing manifest ID syntax.
Renaming an ID creates a different identity. Removed declarations retain attempts.

`initialization.Inputs` holds the full reviewed execution context. It includes
server ID, canonical repository root, complete initialization declaration,
selected absolute executable, complete effective environment, declared server
environment overrides and managed installation identity. Approval and publication
rechecks compare the complete inputs, so effective environment changes during an
apply stop the workflow even when they do not change persisted reuse identity.

`initialization.Inputs.Digest` computes lowercase SHA-256 over compact Go JSON
encoding of `{version: 2, inputs: ...}`. For external commands, omit the effective
`environment` map from this encoding. Preserve the separate `serverEnvironment`
overrides and initialization declaration, including overrides shadowed by
`initialize.env`. For managed commands, include the complete checked environment.
JSON field names and order follow the `Inputs` and `Declaration` structs; map keys
are sorted by the JSON encoder. Empty argument/environment collections normalize
through `omitempty`. Argument order and empty argument values remain significant.
An omitted declared variable differs from a declared variable set to an empty string.

For managed tools, installation identity is `provision.Lock.Identity()`, the same
SHA-256 of the encoded portable lock used for installation storage. It includes
the existing recipe, platform, pinned mise version and opaque native locks.
An empty installation identity means an external command.

External reuse tracks declared server environment overrides, initializer configuration and the
selected executable rather than incidental inherited values. Changing only an
inherited value does not require rerun unless it selects a different executable.
Execution still receives all inherited values with literal overrides applied.
There is no variable allowlist, denylist or filtering. When inherited changes
matter to initializer effects, the contributor must request explicit rerun.
This includes changes to HOME, credentials or runtime settings; OpenLune does not
infer which values a command reads or promise reproducibility of inherited state.

Client selection, native names, tool exposure and manifest paths do not affect
matching. Neither repository contents nor executable contents are hashed.
Changes to source files or an external executable at the same path therefore
need an explicit forced rerun when appropriate. Managed checks retain their
existing installed-file audit limits. Attempts store only the digest, not command
arguments or environment values. They are local reuse records, not proof of
package origin or an audit of initializer effects.

#### Attempt format and transitions

New attempts use the version-2 JSON representation with exactly these fields:

```json
{
  "version": 2,
  "serverID": "repository-index",
  "inputDigest": "<64 lowercase hexadecimal SHA-256 characters>",
  "status": "started"
}
```

Validate the version, server ID, digest and status. Reject unknown fields,
trailing JSON values and malformed or incompatible records. A record for another
server fails rather than becoming fresh work. The only statuses are `started`,
`failed` and `succeeded`. Version 2 uses the version-2 reuse digest above.

Read version-1 records using the original digest encoding: version 1, the complete
effective environment and no `serverEnvironment` field. A successful exact match
can be reused. During approved apply, replace that record atomically with a
version-2 success without executing the initializer. Plan and verify never upgrade
records. Subsequent unchanged applies perform no attempt writes.

If current complete inputs do not match a legacy success, the old digest alone
cannot prove whether only inherited values changed. Require explicit rerun and
explain that limit in review. Legacy failed or started records still require
explicit retry regardless of their digest. Malformed or unknown-version records
require inspection; do not remove them or turn them into fresh work automatically.

Before starting a process, atomically publish `started` through contained local
storage. If that write fails, execute nothing. After a successful exit, atomically
replace it with `succeeded`. Only successful publication counts as success.
On execution failure or cancellation, try to publish `failed`; if that write
fails or the process is interrupted, the saved `started` still requires retry.
New attempt files use 0600 and private directories use 0700, following the shared
writer's path checks and permission-preservation rules. Callers run one apply at
a time. Power-loss durability and process coordination remain outside scope.

The latest attempt replaces any previous success before execution. A failed
rerun followed by a return to older inputs still requires retry. There is no
attempt history or search for an earlier successful identity.

| Local state | Assessment | Default action |
| --- | --- | --- |
| No attempt | Fresh | Run after ordinary apply approval. |
| Matching `succeeded` | Unchanged | Reuse without executing or rewriting the attempt. |
| Changed inputs after `succeeded` | Rerun required | Stop until explicit rerun. |
| `failed` or `started`, with any inputs | Retry required | Stop until explicit retry. |
| Invalid attempt | Error | Inspect and repair local state; no automatic execution. |

A missing successful attempt alone does not imply fresh work: a saved failed or
started attempt prevents implicit retry. If no attempt is saved, work is fresh.
Deleting saved attempts loses this protection and must not be used to
bypass retry decisions. Directory existence or generated output never proves
that initialization succeeded.

#### Explicit retry and rerun interface

`apply` accepts repeatable `--retry-init <server-id>` and
`--rerun-init <server-id>` options. They use resource IDs and only authorize
the current reviewed inputs for those servers. `--yes` approves normal review;
it supplies neither decision. Interactive confirmation does not supply them either.

Retry authorizes only failed or interrupted attempts, even if inputs changed.
Rerun authorizes changed successful inputs or deliberately repeats an unchanged
success. Rerun cannot bypass a retry requirement; retry cannot repeat a success.
Reject both options for the same server, duplicate IDs, invalid/unknown IDs,
servers without initialization, and decisions that do not match the assessment.
There is no blanket retry/rerun-all option or separate initialization command.
Planning shows requirements without executing. Verify and `mcp run` never initialize.

`Assess` and `Requirement.Authorize` implement this decision table independently
of CLI parsing. The executor uses it before writing an attempt or running a
command. Apply checks decisions before execution; pending managed inputs are
checked again after their command is prepared. Unknown server IDs and irrelevant
decisions fail without executing initializers.

### 4b. Execution and failure handling — current

`initialization.Execute` receives context, reviewed `Inputs`, an explicit
`Decision`, and stdout/stderr writers. The caller obtains ordinary approval
before calling it and supplies checked dependency results. Execute runs one
initializer or returns reuse. It does not load a manifest, resolve commands,
acquire mise, install tools or publish native configuration.

The executor checks that the repository root is canonical and reads the attempt
through `state.Workspace`. Invalid or unsafe state fails before execution. An
unchanged success returns reuse without writing or running the initializer.
For a run, it checks that the selected absolute executable is a regular
owner-executable file, then atomically saves `started` before starting the child.
An error saving `started` executes nothing. Managed installation containment and
environment checks remain the caller's provisioning responsibility.

The child receives the declared arguments directly, with no implicit shell. Its
working directory is the repository root. Its environment is exactly the supplied
map, emitted in sorted key order; an empty map supplies an empty environment.
Standard input is EOF. Supplied writers receive stdout and stderr; nil writers
discard output. The executor does not capture or interpret command output.

Successful exit and a noncanceled context permit publication of `succeeded`.
Start errors, nonzero exits and cancellation publish `failed` when possible.
The final write compares the saved `started` snapshot before atomically replacing
it. A failed final write returns an error. Detected changes to state are preserved.
If the saved `started` remains, it continues to require explicit retry. No earlier
success is restored. Errors preserve process and context errors, name the server
and operation, and describe possible remaining effects and manual cleanup. A
successful process followed by a failed save is explicitly reported as such.

An already canceled context returns without writing an attempt. Cancellation
after `started` is saved remains an unsuccessful attempt even if the process has
not started. Cancellation kills the direct child through `exec.CommandContext`.
It does not supervise descendants or guarantee they have exited. Initializer and
installation effects are not rolled back. Callers must run one apply at a time
and trust the selected executable, managed checks and local storage. Existing
writer limits for concurrent replacement and power-loss durability still apply.

Offline tests execute a fixture binary in temporary repositories. They cover
literal values, arguments, complete and empty environments, EOF input, output
streams, saved `started` before effects, success, reuse, explicit retry/rerun,
nonzero exit, start errors, cancellation, unsafe state and publication failures.
Managed lookup and apply have separate offline workflow tests. Real initializer
qualification is described below.

### 4c. Apply integration and qualification — current

The loader copies initialization settings into client-independent specs. The
MCP preview includes the declaration, selected command and environment, latest
attempt snapshot, reuse requirement and any explicit retry/rerun decision.
Managed previews stay pending until installation and command discovery provide
concrete inputs. Planning never executes mise or an initializer.

`mise.Client.Which` queries `mise which <command>` in the existing installed
configuration. It checks the configuration and unchanged locks before and after
the query. Only explicit apply can call it. It may acquire managed mise but never
installs tools or runs the selected command. `provision.Service.PrepareCommand`
checks the returned executable against all saved installation roots before
publishing a version-1 lookup record at
`installations/<lock-id>/commands/<sha256-command-name>.json`. New lookup files
use 0600 and contain `version`, `name` and the absolute `executable`. A query for
the original server command reuses its checked launch record without another
mise query or lookup file. Initializer changes do not change the installation
recipe or portable lock.

`provision.LoadCommand` reads and validates those records offline, including the
executable and installation roots. It layers initializer environment values over
the locked server environment using mise's existing environment rules. A missing
lookup is pending preparation. An invalid record or missing saved executable
fails and requires inspection; apply does not silently replace it. Lookup records
are local preparation metadata and may remain after failed apply.

Apply installs first and rechecks reviewed inputs. If an initializer was pending,
it prepares the command, recomputes the plan and requests a concrete review.
Changes outside installation readiness and newly discovered initializer inputs
stop the workflow. `--yes` approves this additional review but never supplies a
retry/rerun decision. Refusing concrete review leaves installations and lookup
metadata, with no initializer execution or configuration publication.

Before executing, apply recomputes the plan and checks the reviewed attempt
snapshot. Initializers run once per server ID in sorted order, even when several
servers share an installation. Successful attempts survive a later server's
failure and are reused on the next approved apply. After all initializers finish,
apply recomputes the plan again. Only the exact successful attempt updates are
allowed. Changes to declarations, effective environment, executable selection,
locks, ownership or native outputs stop publication. Successful effects remain.

No new shared lock, MCP launch binding or native configuration is published until
all required initialization succeeds. The internal installation launch records,
command lookup metadata and initialization attempts are preparation state and may
already have been saved. Failure does not remove previously published client
configuration or undo initializer/package effects. Configuration publication
uses per-file atomic writes and bounded rollback, with the limits described above.

The saved launch binding includes the optional initialization declaration for
shared-client agreement. Clients using the same server ID must agree on those
inputs, including presence versus omission. Retained claims remain protected.
The selected client and native server name do not enter attempt matching; two
clients using different native names can reuse the same successful attempt.

Plan and apply show the exact declaration, effective command, repository root,
input digest, environment context, requirements and explicit decisions. Managed
environment values are shown; inherited external values are identified as
inherited without being dumped in the preview. Review explains that external
reuse excludes inherited values, that full values remain checked during apply,
and when explicit rerun is needed. Legacy records receive a compatibility
disclosure. The review names possible repository/external effects and reuse limits. Child output
is rendered on stderr as initializer log lines with terminal controls escaped.
Verify reports fresh, changed, failed/interrupted or pending initialization. It
writes nothing and executes no commands. `mcp run` continues to launch saved
server state without initializing or checking attempt outcomes.

Offline workflow tests cover fresh execution, unchanged and second-client reuse,
explicit rerun/retry, managed discovery, declined review, failure, cancellation,
shared-input disagreements, multiple servers and changes during initialization.
The [4c qualification record](internal/initialization/testdata/qualification/README.md)
records a real external Git initializer on macOS arm64, unchanged zero-write
apply, second-client reuse and failure followed by explicit retry. It tests
initialization, not AI-client discovery or MCP protocol behavior. A real managed
package initializer remains unqualified.

### Managed mise boundary — current

`internal/mise.Downloader` receives an absolute private storage directory and an
HTTP client with a finite positive timeout. Creating it reads and writes no files
and makes no network requests.

`Lookup` verifies the stored binary without writing or downloading. Missing files
return an error matching `os.ErrNotExist`. `Ensure` verifies an existing binary
or downloads it if missing. Neither method runs mise or installs tools. Only
explicit apply resolution, installation or missing initializer-command preparation
can call the downloader. The CLI uses repository-local private storage as
described above.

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

### Locked installation and launch — current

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

The MCP workflow connects these services to manifest declarations, review and
native client launch and initialization.

Creating `provision.Service` requires an absolute private storage directory and
a concrete `*mise.Client`. Create that client with
`mise.NewClient(downloader.Ensure)`. The acquisition function supplies the verified
executable only for explicit resolution, installation or initializer-command preparation. Construction reads and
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
mappings, command and environment changes. Provisioning checks the saved launch
paths and environment and publishes its launch record. Before returning,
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
prove their origin. The MCP workflow publishes the combined shared lock for multiple servers. Older
internal lock formats must be resolved again explicitly.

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
and `MISE_*` variables. Caller and discovered environment names follow direct
process entry rules: nonempty UTF-8 without `=` or NUL. Values are UTF-8 without
NUL. Names may contain dots, hyphens, Unicode or a leading digit; they need not be
shell-variable identifiers. Controlled values reported by mise must still agree
with the private environment.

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

`launch.json` is a local version-4 record, published atomically with mode 0600.
It saves the lock, absolute private environment directory, every reported tool's
version and root, and the mapping from each original requirement to its root.
It also saves the command path, environment changes from mise, declared arguments,
final environment. It contains no installed-file inventory.

The final environment combines the controlled base, checked changes from mise and
literal caller settings in sorted key order. Older launch formats fail and require
manual inspection and reinstallation. There is no automatic migration. Version-3
records with installed-file inventories are no longer accepted. Portable version-2
locks and their installation identities remain unchanged.

Launch and reuse check saved paths and environment. They do not query or acquire
mise, read the manifest, resolve versions, download or write files. The mise
integration provides read-only checks for its saved configuration and lock bytes,
installation metadata and environment rules. These checks need no client instance
or executable.

Provisioning checks every reported installation root and its parents for existence
and rejects symlinks in those paths. It checks the saved command and PATH against
those roots. Executable and PATH symlinks may connect recorded roots, but cannot
escape them or dangle. OpenLune keeps installed file modes; the command must remain
owner-executable. The private environment directory uses 0700.

Exhaustive installed-file drift detection is deferred. Launch and reuse do not
read installed file contents or compare file hashes, modes or directory listings.
Edits to executables or dependencies, extra files and missing files inside an
existing installation can go undetected. Missing installation roots or the saved
executable fail before launch. Runtime caches and other package-managed changes
inside installations are allowed. OpenLune does not independently prove package
origin or provide a filesystem or network sandbox.

The mixed-runtime test recipe explicitly sets `PYTHONDONTWRITEBYTECODE=1` and
`CODEGRAPH_NO_DOWNLOAD=1`. Production code has no special handling for either
variable. Application state outside installation directories may change normally.
These tests do not prove compatibility with every mise tool or backend, especially
those that use external installation roots.

`Run` starts the saved absolute executable in the supplied repository root and
attaches the supplied input and output. The AI client invokes it through `openlune mcp run`. OpenLune does not initialize the server or supervise it in the background.
Missing or invalid state fails with inspection and apply guidance. Launch and reuse work without managed mise.

Callers must trust the saved records, private storage and its parent directories,
and run one operation at a time. The service does not protect against concurrent
changes, hostile replacement, hard links or mounts, or guarantee that writes
survive a power loss. The [qualification evidence](internal/provision/testdata/qualification/README.md)
describes the actual mixed-runtime and native-tool checks and their limits.

## Broader support contracts — open

The [planned increments 5–8](PROJECT_BRIEF.md#broader-support-sequence--planned)
separate skills, agent tool access, provisioning coverage and additional hosts.
The questions below must be resolved in this document before the corresponding
implementation. They do not extend the current manifest or guarantee native
client support. Check current official dependency interfaces when settling each
contract and record the sources and versions used.

Skill decisions and implementation are recorded in the [repository skills contract](#repository-skills--current).
The questions below concern later increments.

### Agent access composition

Portable capability and native-tool composition is implemented under
[selection and rendering](#selection-rendering-and-capability-mapping--current).
Agent references to declared MCP tools remain deferred and outside the active
increment sequence. If revisited, keep them separate from native requests and
settle how they compose with explicit or inherited built-in access.

MCP references should identify declared servers by resource ID; adapters translate
those IDs to native names. Define checks against explicit server exposure and
the handling of tool-name encoding or collisions through documented client
interfaces. An offline declaration can name a requested tool but cannot prove
that a running server advertises it. Neither an agent grant nor a skill's metadata
should silently rewrite server exposure. Preserve the current exact-grant policy
and disclose client overrides, approvals and limits on effective enforcement.

### Mise options and host portability

Additional recipe checks use the current generic integration first. If backend
options are needed, settle their supported mise representation, value types,
ownership and effect on recipe equality, portable locks, installation identity
and initialization reuse. Do not parse backend lock contents or infer runtime
prerequisites. Explicit lock refresh remains a separate unresolved interface.

Current provisioning locks carry one platform and resolution requests
`macos-arm64`. Before adding hosts, choose how shared locks retain resolutions
for multiple hosts and how apply selects or prepares the local one. Specify old
lock compatibility, format revisions, review changes and whether existing local
installation identities remain usable. Do not silently replace another host's
resolution or reuse incompatible launch state.

Keep Go host identifiers, mise platform selectors and release asset identifiers
distinct. Identify the required changes to pinned acquisition, private base
environments, executable discovery, path containment, file permissions and
process cancellation. Missing implementation can justify an unsupported-host
error; absent runtime evidence alone must remain a qualification disclosure.
Cross-compilation, successful acquisition and actual workflow execution are
separate evidence levels.

## Website and documentation — planned

Use one static Astro project under `docs/`, with a custom Astro homepage and
Starlight documentation. Prefer Markdown for documentation and use MDX only when
a page needs components. Keep Starlight's navigation, search and content components
with limited branding changes. Do not introduce a separate UI framework initially.

Use `src/pages/index.astro` for `/` and content beneath
`src/content/docs/docs/` for `/docs/`. The first `docs` is Starlight's content
collection directory; the second creates the public URL prefix. Set Astro's
`site` to `https://openlune.io` and leave `base` unset for a whole-domain deployment.
Use the selected Starlight version's supported content loader and schema.

Keep the npm package, lockfile and build configuration inside `docs/`. Pin a
supported Node version for local use and CI when scaffolding. Node is required
only to build the website, never to build or run the CLI. Generate `docs/dist/`
without committing it, dependencies or Astro caches. Reuse the master artwork in
`assets/` without maintaining a separate edited copy.

GitHub Pages with GitHub Actions is the proposed host. Confirm repository Pages
availability, the default branch, domain control and existing DNS/hosting before
enabling deployment. Pull requests validate the site without publishing it.
Production deployment must publish only a successfully checked build from the
chosen publication ref. No application server or database is required.

The [implementation plan](WEBSITE_PLAN.md) defines the work and acceptance checks.
No website build, hosting or DNS configuration is implemented by this decision.

## Verification practice

Use temporary repositories and fake homes, never contributor configuration.
Ordinary tests need no network, installed clients or paid model calls. Focused
tests cover invalid manifests and sources, client selection failures, rendering
and tool mappings, and create → verify → no-change workflows. They also cover
ownership conflicts, changes after confirmation, retained resources, permission
changes, publication rollback and failed cleanup, and mise download or integrity failures.

Real mise download checks are opt-in. Before claiming runtime qualification,
record an actual client run with its version and execution context. Offline
fixtures alone do not provide that evidence.

The manual-only project in `testdata/manual/project` is copied to a temporary
directory before running the built CLI. Its walkthrough covers configuration
changes and optional client checks; its presence does not establish runtime
qualification.
