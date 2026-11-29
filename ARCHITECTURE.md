# OpenLune architecture

This guide owns boundaries that matter across packages.
[PROJECT_BRIEF.md](PROJECT_BRIEF.md) owns product intent. Unless marked planned,
behavior below is implemented. Code and tests own format details; existing
implementations and fixtures do not make a restriction a product requirement.

## Boundaries and dependencies

| Responsibility | Owner |
| --- | --- |
| Commands, selection, review and confirmation | [CLI](internal/cli), wired by [cmd/openlune](cmd/openlune) |
| Decode declarations and load contained sources | [manifest](internal/manifest); [spec](internal/spec) holds resolved data |
| Native formats, discovery and capability mapping | [adapters](internal/adapter); rendering executes nothing and writes no files |
| Compare, protect ownership, publish and verify | [planning](internal/planning), [application](internal/application), [state](internal/state), [verification](internal/verification) |
| Package resolution and installation interfaces | [mise](internal/mise) |
| Installation reuse, checked commands and server bindings | [provision](internal/provision), [mcp](internal/mcp) |
| Execute initializers and reuse successful attempts | [initialization](internal/initialization) |

Mise owns tool syntax, backends, versions and dependencies. AI clients own native
discovery, tool availability and permissions. Keep installation, launch,
initialization and publication separate where their inputs and effects differ.

## Validation and compatibility policy

Every rejection must protect declared intent, contributor files or an execution
boundary, or identify an actual dependency/implementation limit. Check the
applicable native interface before narrowing inputs; CLI syntax need not govern
configuration files. Missing runtime evidence is a [qualification](QUALIFICATION.md)
limit, not a ban.
Accept supported choices beyond tested examples and preserve explicit settings.
A valid declaration the selected client cannot express is a
[deviation](#review-and-publication), not a rejection.

Validate at the operation that needs the information. Missing preparation files
need not break a saved launch. Compare meaningful inputs before invalidating
state; do not require metadata completeness for convenience.

Each local record has one current format. An unreadable record fails with its
path and decode error. Read or convert older formats only where the brief
promises compatibility for them.

## Manifest and sources

The default is `openlune/manifest.yaml`, format `"0.1"`. Explicit client/manifest
choices override saved checkout-local choices. Plan/apply can save them; verify
never prompts or saves. Public targets are `copilot`, `claude-code`, `codex`,
`antigravity` and `cursor`. No client is selected silently. `-C`/`--directory`
selects the project root for one invocation.

The optional top-level `commit` lists the clients whose generated outputs the
repository commits; omitted commits nothing, and `[]`, unknown and duplicate IDs
are rejected. With it, one plan, apply or verify covers every listed client
without prompting, with one review and one confirmation. A chosen client the
list omits is set up beside them for this checkout and keeps the rules below,
except for the listed outputs it shares.

The [loader](internal/manifest/manifest.go) owns the schema. Unknown or
unimplemented fields fail rather than disappear. IDs are lowercase portable path
components validated by the loader; native name and directory constraints belong
to each adapter. Sources resolve beneath the manifest directory; contained
relative links are supported. Preserve literal prompt and instruction bytes,
including frontmatter-shaped text. Do not evaluate templates,
URLs or shell substitutions in source content. A committing manifest is the one
exception: Git can check a commit out with CRLF or LF, so its instruction and
agent prompt sources are rendered with LF, for every client of the repository.
Skill files stay byte copies.

### Instructions

`instructions` maps resource IDs to a source and optional `paths`. Each entry is
published and owned separately under its ID; scope comes from `paths`, not the
name. Omitted `paths` applies an entry to the whole repository and goes to the
client's project-wide file, so at most one entry may omit it; `[]` is rejected
rather than read as omitted. Patterns pass unchanged to the client's native
matcher; OpenLune evaluates no globs. Claude Code renders `.claude/rules/<id>.md`
with a `paths` list, Copilot `.github/instructions/<id>.instructions.md` with
`applyTo`, and Cursor `.cursor/rules/<id>.mdc` with unquoted `globs` and `alwaysApply:
false`, the source bytes following the frontmatter. Copilot and Cursor split
their field at commas, so a pattern containing one is a deviation. Codex scopes
only by directory through nested `AGENTS.md` files, and Antigravity's glob rules
are not rendered; there a scoped entry is a deviation. A scoped entry a client
cannot express is not applied rather than widened to the whole repository,
which would merge it into the shared project-wide file. The project-wide file
is the same for every ID, so moving the whole-repository role to another ID,
by renaming the entry or by scoping it and adding a new one, moves its record
to the new entry and rewrites the file only if its content changes.

### Agents and tool choices

Omitted capabilities inherit client defaults; `[]` requests no portable tools.
A selected client's list replaces the shared list. Model and effort retain their
native meaning. Portable file, web, shell and delegation capabilities select
native tools whose full capability footprint was requested. A requested
capability available only through a broader tool selects that tool as a
[deviation](#review-and-publication) naming what it also grants. Copilot's file
search combines find and search, and its web tool combines search with URL
fetch; URL fetch can be requested alone.
Tool selection is not a sandbox: editing can reveal content or require prior reads.
Shell execution can affect files and networks beyond separately selected tools.
Claude includes Read for background command output, without requiring files.read.
Delegated children use their own native profile's tools and permission model;
the caller's selection does not constrain them. Native nesting, execution-context
and workspace limits stay with the client. Shared lifecycle tools remain explicit
native additions rather than portable grants.

Client-specific `nativeTools` add to an explicit capability selection (`[]` allows
native-only use). Inherit-plus-additions cannot currently be represented. Let the
client resolve native selectors; composition removes exact duplicates only.
Claude rejects a portable grant that would override a parenthesized native
selector for the same tool. Keep the selector and remove the conflicting
capabilities. Claude's Agent(...) target list applies only to main-agent execution
via `claude --agent`; it is ignored when the profile runs as a subagent.
Codex and Cursor custom agents inherit parent tools; explicit capabilities or
native additions cannot be represented and are a deviation to inherited tools.
Antigravity agent models use native tier selectors and have no independent
effort control; a declared effort is a deviation. Its Markdown profile uses
documented native file tools for portable read, find, search and write
selections. Explicit agent tools replace native defaults and exclude inherited
MCP unless the agent lists servers; its mandatory collaboration control remains
available. All-tool additions remain outside the current scope. Where a client
can express them, preserve empty selections and disclose client launch limits
instead of substituting inherited tools.

An agent's `skills` list names declared skills by resource ID; the loader
rejects unknown IDs. Omitted leaves skill access to the client and `[]` requests
none. A list grants skill access, not a restriction to the listed skills: no
client limits an agent to specific skills. Claude adds `Skill` to an explicit
tool list and removes it from inherited tools for `[]`; it does not preload
skill content. Copilot agents always keep their skill tool, so `[]` is a
deviation. Antigravity agents reach skills by reading files; an explicit tool
list without `view_file` gains it as a deviation. Codex and Cursor agents
inherit skills with their parent's tools, so `[]` is its own deviation.

An agent's `mcp` list names declared servers by resource ID; the loader rejects
unknown IDs. Omitted leaves MCP access to the client and `[]` requests none. A
listed server is granted as exposed by its own `tools`, with that server's
exposure deviation; there is no per-agent tool list. MCP names in `nativeTools`
stay rejected in favor of this list. Inherited tools reach every server of the
session, declared or not, and no client narrows them, so a list is a deviation
there. Claude adds `mcp__<name>__*` to an explicit tool list and
disallows `mcp__*` on inherited tools for `[]`; a grant needs a server name of
letters, digits, hyphens and underscores, the only names Claude documents as
unchanged in tool names. Copilot adds `<name>/*` to an explicit list, matching
the configured server name whatever form its tool names take; inherited tools
cannot drop servers, so `[]` there is a deviation. Antigravity's `inheritMcp`
is all or nothing: listed servers set it to true on an explicit tool list,
which keeps its own tools and reaches every session server, the same
deviation; `[]`, or no list on explicit tools, sets it to false. Its
profile `mcpServers` field is not rendered while its documentation pages
disagree on profile fields. Codex and Cursor agents inherit the session's
servers, so `[]` is a deviation. [QUALIFICATION.md](QUALIFICATION.md) lists the
observed forms.

### Skills

Local skill directories supply `SKILL.md` metadata and supporting files. The
loader accepts descriptive metadata and the Agent Skills `allowed-tools` string,
which plan shows; its native tool names are not interpreted, and a client that
ignores this pre-approval broadens nothing, so it is no deviation.
Client-specific frontmatter is currently unsupported and must not be silently
stripped. Copy literal bytes and execute intent without running scripts. Links
must stay within the skill. Reject source/output overlap that would change the
next source snapshot.

Publish separately owned files under the resource ID. Owning files does not grant
ownership of the directory. Client discovery can overlap or be overridden by
other configuration.

## Review and publication

Plan executes no package, initializer or client code. Apply reviews declarations,
rechecks inputs, prepares dependencies, initializes and publishes. Command discovery
inside approved managed tools needs no extra review. Material changes outside that
approval stop apply. `--yes` does not bypass conflicts, accept deviations or
authorize initialization retry/rerun.

A deviation is a valid declaration the selected client cannot express. The
adapter renders the client's closest behavior and reports the resource and the
outcome; invalid input still fails. Plan flags each deviation on its resource.
Apply needs explicit acceptance of unaccepted ones: the interactive confirmation
or `--deviate`. Ownership records each client's accepted deviations by outcome,
so only new or changed ones are asked again. A listed client's deviations need
acceptance only when apply writes its outputs; outputs already in place were
accepted by whoever committed them.

Check renders the manifest for every registered client from the manifest and
its sources. It reads no selection, ownership or installation and writes
nothing; without `commit` it reads no existing output either, so its result
does not depend on the checkout or host. For a committing manifest it compares
each listed client's outputs in the working tree with the rendering by the
listed-output rule, without ownership: whole files with a skill file's
owner-execute bit, shared-document entries alone. A clean clone gets the same
result with either line ending, provided Git checks a skill's source and its
copies out alike. A rejection by any client, or a differing or
missing listed output, fails it; deviations do not. Each stdio server of a
committing manifest gets one passing note naming its `install.tools`, `secret:` sources
and `initialize`, which have no effect without OpenLune. It also names
clients that render a shared output differently from the manifest, which one
checkout cannot set up together; each is still valid alone, so this passes.
Committed files hold one rendering, so two listed clients that differ there
fail check, and plan and apply reject the manifest. Check renders a committing
manifest's plain stdio entries, the ones the repository commits.

Default review expands only the resources apply would change, with their
commands, literal arguments and declared overrides, including launch-only edits.
Unchanged resources stay on one line. Deviations, removals and actionable
failures always remain visible. Unchanged resources in full, file diffs, hashes
and repository notices belong behind `--details`. A note is printed only where a
declaration behaves differently on the selected client than it reads, such as a
tool list the client can refuse to run; behavior that holds for every
declaration belongs in documentation, not in each review. Apply asks for
approval only when it would write, install, prepare or initialize something.
Review goes to standard output. Progress and failures go to standard error, as
do prompts unless only standard output is a terminal. Presentation flags never
alter authorization. Escape terminal controls without changing source content;
never print inherited environment values. MCP stdout is reserved for protocol
traffic.

Protect unmanaged destinations and local edits. Shared files and native configuration entries require
agreement among participating clients; private outputs stay independent. Preserve
unrelated JSON and TOML values. Native entries and saved launch bindings must agree.
Planning turns each owned output the selected client no longer declares into a
removal, which apply performs with the other changes and rolls back with them.
It deletes an owned file, removes an owned entry from a shared document without
deleting the document, drops the saved launch binding of a server no client
claims, and releases only the selected client's claim on an output another
client claims. A client's claim names the resource that renders the output
now, so a renamed resource keeps its output; two resources rendering one output
at once are rejected. Launch settings are removed with their last stdio server.
A locally edited output stops planning before anything is removed; one that is
already gone only releases its ownership. A whole file other than a skill file
is not edited when only its line endings changed between CRLF and LF: its
record identifies it either way, with or without `commit`. Directories
emptied by a removed skill's files are removed up to the skill's directory.
Verify reports a pending removal like any other unapplied change. Adoption does
not exist.

Listed clients' outputs follow the rendering, not the checkout's record. One
equal to the rendering is up to date whoever wrote it; one that differs or is
missing is a reviewed change, and plan warns when it replaces content this
checkout has no record of writing. Unrelated shared-document entries stay.
A listed whole file other than a skill file counts as equal to the rendering
when it differs only in CRLF against LF line endings; apply still writes the
rendering as it is.
An output a listed client renders is a listed output for every client of the
run that renders it. Apply records the listed outputs it writes or finds in
place and drops records of ones already gone; recording alone needs no
approval. A contributor's own client keeps the record's rules for its other
outputs and its deviations. Outputs no longer rendered are removed only with a
record, as above. A committing repository has no MCP launch settings; ones
saved before are removed under the usual rules.

Publish complete files with ownership last. On a returned publication error,
undo writes only while the published result remains unchanged; preserve intervening
edits and report incomplete cleanup. Preserve existing permissions except explicit
skill execute intent. Host rename/permission semantics apply; Windows replacements
are not guaranteed atomic. Package and initializer effects are outside rollback.

Assume trusted local directories and one apply at a time. Output/state paths reject
symlinks to prevent redirected writes. There is no general crash recovery,
cross-process coordination or protection against hostile directory replacement.
After a failed apply, report affected resources and keep ownership and attempt
records; never discard them to let a retry succeed.

## Installation and launch

Stdio MCP declares a command, literal arguments/environment, optional inherited
environment or OS credential-store references (one reference or an ordered list
per target) and optional ordered `install.tools` requirements. Pass
tool/version text unchanged to normal `mise install`. Do not add a backend
allowlist, dependency lock or resolver graph.
`install.env` and `install.envFrom` declare installation settings, such as a
registry or proxy, with the same syntax and reserved names as launch settings.
Only `mise install` receives them, because it runs package code; discovery and
launch do not. Nothing is inherited implicitly from the contributor's shell.
Fresh installations can resolve different transitive versions; unchanged reuse
never upgrades packages.

Installation reuse depends on tool requirements, literal install environment,
install reference lists and host; resolved reference values do not, so rotating
a credential does not reinstall. Server launch settings are independent;
launch-only edits reuse tools and missing command lookups can be prepared
without reinstalling. Installations for other tool sets stay in place
for reuse.
The pinned mise download is verified acquisition provenance, not a reuse policy.
Private storage isolates managed execution from personal mise settings. It is
the checkout's `.openlune/provision` on Unix. On Windows it is
`%LocalAppData%\openlune`, and installation directories use the first 16
characters of their identity: package files nested below a checkout would
exceed the 260-character path limit. Installations stay separate per checkout
there too: the canonical checkout root is part of the identity, so checkouts
never share an installation or its managed HOME, and a moved checkout installs
again. A different installation at the same shortened name fails as a
requirements mismatch. The acquired mise executable is shared. Deleting a
Windows checkout leaves its installations in place. An executable Windows starts still
needs a full path under 260 characters: with a 20-character user name, at most
176 characters below its installation directory. Deeper data files work where
the tool reads them with long-path access.
Each installation gets a fresh managed HOME in machine-local user state
(`$XDG_STATE_HOME` or `~/.local/state` on Unix, `%LocalAppData%` on Windows),
saved in its launch record. Managed tools run from the repository root, and tools
that refuse a root containing HOME would otherwise reject it. Tool state there is
not disposable cache. Deleting a checkout leaves its managed HOMEs behind,
including any credentials tools stored there.

Use mise's supported `ls`, `where`, `which` and `env` interfaces. Preserve reported
roots, runtime variables and PATH order. Managed commands stay within checked
private installation/system paths, with no fallback to contributor PATH. Reserve
only overrides needed for isolation, including managed HOME, PATH and MISE_* and
Windows home/configuration/system-root aliases. Environment keys follow host case
semantics; ambiguous aliases in one layer fail. Explicit scratch choices remain
configurable. Revisit representations that reject supported package layouts.

Saved launch checks executable and runtime boundaries without acquiring/querying
mise, requiring disposable preparation files or inventorying package contents.
Restore preparation files only when needed and preserve edits. Acquisition failure
before package execution is retryable with ordinary apply. Failures with possible
package effects retain them and identify the installation for inspection. An
installation directory without a launch record never finished: plan shows it as
an install, and apply replaces the directory after the usual approval. An
installation in progress looks the same, so installing holds a lock beside the
directory and a second apply stops instead of replacing it. A record that
exists but cannot be used still stops with the directory to move.

External commands use effective inherited PATH, or explicit paths relative to the
project root/absolute paths; invalid explicit paths never fall back. They may use
executable symlinks. Windows uses effective PATHEXT and native drive-relative
resolution. Arguments and environment receive no implicit shell expansion. Batch
wrappers use the system command interpreter with checked argument encoding;
unsupported forms fail before execution. Initializer cancellation stops the
direct child, without descendant supervision.
[Process commands](internal/processcommand) and
[external lookup](internal/externalcommand) own platform details.

Copilot and Claude can share an exposure entry in `.mcp.json`. Claude does not
filter by a tool list; its stdio entry still renders the declared one, which
Copilot enforces. Claude skips an HTTP entry whose `tools` are names, so its HTTP
entry has none, and Copilot's omits an unrestricted list, which it reads as all
tools. A restricted HTTP declaration renders differently for the two, and a
checkout with one of them set up rejects the other as a shared output conflict
rather than broaden Copilot's filter. The adapter states that limit on the
entry, so the conflict names the server and the way out: drop the restriction.
Copilot
also emits matching `.github/mcp.json` entries for JetBrains Copilot CLI sessions;
Copilot's same-name root-file precedence avoids duplicate registration. VS Code
coverage targets its native Copilot harness, not deprecated editor-managed Local
sessions. Codex uses project TOML configuration; Antigravity CLI/App and Cursor
use their native project JSON settings. Merge and protect separately owned
entries while preserving unrelated native settings.

Without `commit`, stdio entries invoke the stable absolute OpenLune binary
through `mcp run`. With it, every client gets a plain entry of the declared
command, arguments and literal environment, without a working-directory
setting. Each `envFrom` target reads one variable of the client's environment:
its first `env:` source, otherwise the variable named like the target. Claude
Code and Copilot write it as `${NAME}`, Cursor as `${env:NAME}`. Codex can
forward a variable through `env_vars` only under its own name, so it forwards a
target that has no `env:` source or names itself among them. Antigravity has no
reference but starts the server with its own environment, so the same targets
arrive without being written. Targets a client cannot pass are omitted as deviations. Literal entry text a
client would expand is rejected for that client, as header text is; Codex and
Antigravity pass it literally. Plain servers install nothing, run no
initializer and have no launch binding; bindings saved before are dropped as
for an HTTP server. Only verify looks up their command, by the rules external
commands follow, and a missing one is a finding apply does not resolve; a
variable an entry reads that verify's own environment lacks is a notice, as an
`env:` target is. The observed CLIs start a project-level server in the
directory they were launched in and resolve a relative `cwd` against it, so no
committed entry can name the repository root; a command or argument relative
to the root needs the client launched there. Antigravity App starts the server
in `/`.
Copilot, Codex and Antigravity support named server tool restrictions.
Antigravity's native empty allowlist exposes all tools, and Claude and Cursor
have no exposure filter beyond omission or a list containing `"*"`. Those
declarations are deviations that expose every server tool. Server exposure does
not grant agent MCP access; an agent's `mcp` list does. Verify checks files and declared executable
prerequisites offline; it does not require an installed AI CLI to check desktop
configuration.

HTTP MCP declares a URL, emitted unchanged into native client configuration.
Clients own URL interpretation, connections, authentication and credential storage.
`headers` are literal values. `headersFrom` values are templates of literal text
and `${env:NAME}` references, parsed once by the loader; each
[adapter](internal/adapter) writes the references in its client's native form
and the client resolves them when it connects. OpenLune never reads those
variables. Any other `${`, and a bare `$NAME`, is rejected in both maps: clients
expand these forms in header strings and document no escape, so the text could
not stay literal. `secret:`
references are unavailable because no OpenLune process sits between the client
and an HTTP server. A header the client cannot source from its environment is
omitted as a deviation rather than rendered as unresolved text. Plan names the
variables the client must find in its own environment.
Plan, apply and verify do not contact HTTP servers. HTTP entries have no installation,
initializer or launch binding and do not require an OpenLune launcher. Changing a
stdio declaration to HTTP removes its saved launch binding while retaining any
installed files. This prevents an obsolete local process from being launched.

`mcp run` launches only local stdio processes using saved absolute state from the
repository root. It never reads the manifest, initializes, resolves packages or
downloads.
Launch bindings save environment references separately from installation inputs.
Only `mcp run` resolves launch `env:` references from its inherited environment and
`secret:` references through the injectable `credentialstore.Store` boundary,
after checking the saved executable and immediately before starting the child.
Apply resolves install references the same way from its own environment,
immediately before running `mise install` for an installation, after checking
that every pending installation's references resolve; plan never does.
Resolve each target in order to its first present value, including an empty value;
only unset environment variables and credential not-found fall through. Other store
errors and invalid values abort; all-missing errors identify the attempted
references and applicable setup commands. Scalar and singleton declarations are
equivalent. Resolved values stay in memory in the child or install process
environment; they never enter recipes, saved state or review output. Launch
reference edits are launch-only and obey the same host aliases and managed
isolation rules as literal targets. They do not affect executable discovery or
initializer inputs.
After a successful apply, and in verify, OpenLune asks the store whether each
launch target's `secret:` references exist. It reports presence only and
resolves nothing. A target is satisfied when any referenced credential is
stored. A target with none stored is a verify finding and an apply notice,
never an apply failure. If it also has an `env:` reference, or the store cannot
answer, it is a notice in both, because only the launching client's environment
or a working store can decide. Apply repeats the notice for an `env:` target
only when it changed that server; verify always shows it. The lookup must not raise an OS prompt: Keychain
is asked for item attributes and Secret Service is searched without unlocking,
neither reading a value. A locked Secret Service collection that returns no
match cannot answer, since it need not list its items while locked; Windows Credential Manager, which never prompts, has
its value read and discarded.
Clients own server lifecycle; OpenLune is not a supervisor. SIGINT or SIGTERM
before the server starts aborts the launch. Afterwards, `mcp run` forwards every
SIGINT, SIGTERM, SIGHUP and SIGQUIT to the direct child and waits for it to exit,
without grace period or kill. A signal ignored on entry, such as SIGHUP under
`nohup`, stays ignored. SIGKILL cannot be forwarded: a client that kills
`mcp run` leaves the server running. `mcp run` exits with the server's status,
or 128 plus the signal number when a signal ended the server. Windows has no
signal delivery to another process: console events reach the server directly,
and OpenLune neither forwards nor kills but waits.
Relocation currently requires inspection and reapply.

The credential-store boundary also serves `secret set/delete`. Its fixed per-user
OS namespace is independent of clients, repositories and executable paths.
`secret set` takes hidden terminal input; MCP launch never takes credential input
from stdin or writes diagnostics to stdout. The OS may show its own unlock/access
UI when a value is read or written. The OS adapter uses Keychain, Windows Credential Manager or Linux Secret
Service without disk fallback. Provider errors are reduced to safe categories
before presentation; arbitrary provider text must not expose credential data.
Hidden input reuses the CLI's terminal framework and refuses its process-wide
trace/debug switches so input diagnostics cannot persist credential keystrokes.
Values travel in memory or private IPC, never subprocess arguments.
OS size limits and access prerequisites remain native limits.

## Initialization

An optional initializer runs directly from the project root with EOF input after
installation and before publication. Select its executable independently from the
server command. Managed initialization uses the checked tool environment; external
initialization inherits apply's environment. Apply server overrides first, then
initializer overrides.

Reuse success across clients when meaningful inputs match. Shadowed server values,
server arguments and acquisition-version changes do not repeat initialization.
Recheck effective execution context during apply; do not persist incidental external
inherited values as reuse identity. Repository/executable contents are not tracked;
contributors request rerun when those or inherited settings matter.

| Previous attempt | Action |
| --- | --- |
| None | Run within approved apply. |
| Matching success | Reuse without execution or routine writes. |
| Success with meaningful changes or deliberate repetition | Require `--rerun-init <id>`. |
| Failure or interruption | Require `--retry-init <id>`; effects may remain. |

Record attempts before execution so interruptions cannot become fresh work.
Successful effects remain if later work fails.

## Release notice

Release builds tell contributors about a newer release after a successful
`plan`, `apply` or `verify`, on standard error. The
[check](internal/releasecheck) runs after the command and asks the GitHub
latest-release API at most once a day per user. It records the attempt in
machine-local user state before sending the request, so an offline,
rate-limited or interrupted host does not retry on every run, and keeps the
newest release seen for the runs in between. The client timeout bounds how long
the check delays exit. Failures are silent. There is no check for development
builds, `mcp run`, a standard error that is not a terminal, a nonempty `CI`, or
a nonempty `OPENLUNE_NO_UPDATE_CHECK`. The notice prints the install command for
the host, which replaces the binary, and links to the releases page.

## Install scripts

`docs/public/install.sh` (macOS, Linux) and `install.ps1` (Windows) are served
from the website root and are both the install and the update path. They take
the latest release, or the tag in `OPENLUNE_VERSION`, check the host's archive
against the release's `checksums.txt` and replace only the binary, at a fixed
per-user path outside user state: `~/.local/bin/openlune` or
`%LocalAppData%\Programs\OpenLune\openlune.exe`. The path stays fixed because
applied client configurations launch MCP servers by the absolute executable
path. A binary that serves MCP can be replaced while it runs: by
rename on Unix, and on Windows by moving it aside under a unique
`openlune.exe.*.old` name, which a later run removes once nothing runs it. The
scripts print a PATH hint rather than edit shell profiles or the user PATH, and
do not verify build provenance.

## Website

One static Astro project in `docs/`, with a custom homepage at `/` and Starlight
at `/docs/` ([website README](docs/README.md)). Use Markdown and supported routing,
minimal branding changes and master artwork from `assets/`. Keep dependencies
separate from the Go CLI. Documentation has one guide so far; the overview is
still a placeholder.

GitHub Pages through Actions is proposed, not configured. Confirm hosting/domain
control before deployment; local work does not require DNS. Pull requests validate
without publishing. Check getting started, links, search and mobile/desktop
navigation before claiming completion.

## Runtime qualification

[QUALIFICATION.md](QUALIFICATION.md) owns observed runtime support, environments,
limits and replay commands. Offline verification does not prove client discovery
or effective permissions.
