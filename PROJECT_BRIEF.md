# OpenLune product brief

OpenLune is a FOSS CLI that treats a repository's AI development environment as
code.
Maintainers declare instructions, agents, skills and MCP servers once.
Contributors choose an AI client, review the setup and apply it.

## Contributor outcomes

- Preserve authored content, version requests and explicit tool choices. Use
  native features faithfully; never silently broaden access or substitute intent.
  Where a client cannot express a declaration, name the deviation and set it up
  only once the contributor accepts it. One exception: where the repository
  commits generated files, CRLF and LF line endings count as the same, so
  instructions and agent prompts are generated with LF.
- Make `plan → apply → verify` predictable. Plan previews without execution;
  apply prepares and publishes the reviewed setup; verify checks local
  configuration and prerequisites without claiming actual client discovery.
- Let maintainers see what every client makes of a manifest before
  contributors do. `check` reports each client's deviations and rejections
  without selecting a client or reading the checkout's setup. Where the
  repository commits generated files, it also fails when they differ from the
  manifest.
- Reuse working state. Unchanged apply writes nothing, launch-only edits do not
  reinstall tools, and switching clients does not repeat successful initialization.
- Keep package resolution with mise and discovery, permissions, authentication
  and server lifecycle with the AI client. Contributors should not need to repair
  internal records or learn package-resolution internals for ordinary use.
- Review meaningful changes, commands, declared overrides, deviations and effects.
  Ask again only when approved work changes materially. Keep internal details behind
  `--details`, while retaining actionable failures and resource-removal notices.
- Make complexity earn its cost. Restrictions and bookkeeping must protect a
  concrete outcome. Metadata completeness, dependency-graph reproduction and
  collecting qualification records are not product goals.

## Current scope and limits

Local state written before the first release has no compatibility promise.

The `copilot`, `claude-code`, `codex`, `antigravity` and `cursor` targets support
project instructions, custom agents, local skills and stdio or HTTP MCP through
native repository configuration. Instructions can also be scoped to path
patterns, which Copilot, Claude Code and Cursor apply natively. Codex shares one
target across CLI and Desktop. Copilot shares one target across CLI, Desktop,
the native Copilot harness in VS Code, and Copilot CLI sessions in JetBrains;
other IDE execution modes are outside that claim. Cursor targets the desktop
editor. Antigravity shares one target across its CLI and desktop App; Gemini
CLI, consumer Gemini, Gemini Code Assist and separate Antigravity IDE/extension
integrations are outside scope.
Native interfaces and runtime qualification are distinct: see
[QUALIFICATION.md](QUALIFICATION.md).

Agents preserve native model and effort requests where representable. Codex and
Cursor agents inherit their parent tool surface. Antigravity custom profiles
support portable file read, find, search and write selections through documented
native tools. Copilot, Claude Code and Antigravity also map web fetch, web
search, shell execution and agent delegation. Agents can name the declared
skills they use, which grants skill access where the client makes it
selectable, and the declared MCP servers they use, each as exposed by the
server's own tool list. Antigravity models use native tiers, with no
independent effort setting; its mandatory collaboration tool remains available.

A valid declaration the selected client cannot express is a deviation, not a
failure: path-scoped instructions on Codex and Antigravity, and on Copilot and
Cursor a pattern containing a comma, which are not applied; agent tool
restrictions on Codex and Cursor, a capability Copilot offers only through a
broader tool, agent effort on Antigravity, an agent without skills where the
client always offers them, agent skills on Antigravity without file reading,
an agent MCP selection its inherited tools or Antigravity's all-or-nothing grant
exceed, restricted MCP exposure on Claude Code and Cursor, empty MCP exposure
on Antigravity, whose empty allowlist exposes all tools, and HTTP MCP headers
read from the environment that Antigravity cannot express at all and Codex can
express only as a whole value or an `Authorization` bearer token; such a header is omitted.
Likewise, a plain stdio entry omits a variable that Codex and Antigravity can
pass only under its own name. Plan
names each deviation and what the client does instead. Apply sets up the complete environment once the contributor
accepts them; `--yes` alone does not. Accepted deviations are remembered per
client until they change.

Compatible MCP declarations share native entries where clients use the same path.
An HTTP server with a restricted tool list is not compatible between Copilot and
Claude Code: a checkout sets up one of them for that server, and `check` names
the pair.
MCP installation and direct initialization are reused across all clients. HTTP
connections and sign-in belong to the client; successful apply does not depend on
authentication or start MCP servers. HTTP servers can declare literal request
headers and headers that reference environment variables; the client reads those
variables from the environment it is launched from, and their values never enter
generated configuration or OpenLune state. Local stdio servers can source named
credentials from the contributor's OS credential store or the launching client's
environment without storing their values in generated configuration or OpenLune
state. Contributors set and delete credentials independently of repository setup;
all clients and checkouts reuse the same per-user names. Apply and verify name
referenced credentials that are not stored yet, never their values.

Managed provisioning is implemented for macOS arm64 and amd64, Linux amd64 and
arm64, and Windows amd64. macOS amd64 and Windows still need client
qualification, and Linux arm64 has no runtime observation yet; the
[qualification guide](QUALIFICATION.md) owns observed results and replay
instructions.

OpenLune is required to manage the environment, not necessarily to use it.
Generated files stay local to a checkout unless the maintainer chooses
otherwise: a manifest can list clients under `commit` whose generated files the
repository commits, and contributors who use one of them need no OpenLune.
Plan, apply and verify then cover all of them in one run, and a
contributor's own client is set up beside them for that checkout. Every client
then gets plain stdio MCP entries that work without OpenLune: the declared
command, arguments and literal environment, with each inherited or stored
credential read from a variable of the client's environment. Managed tools,
initializers and the credential store are not used at launch; contributors
bring the runtime and set the variables. A server that runs a file from the
repository starts only where the client starts it in the repository root: the
observed CLIs use the directory they were launched in, the Antigravity App
uses the filesystem root, and a committed entry cannot name the repository's.

OpenLune protects unmanaged configuration and local edits, except outputs of
listed clients: the manifest decides those, so apply replaces a differing one
after review, and plan says when this checkout has no record of writing it.
Removing a declaration from the manifest is part of the reviewed setup: plan
shows the covered clients' outputs of that declaration as removals, and apply
removes them with the same approval as other changes. Only outputs that still match what
OpenLune published are removed, and an output another client still uses stays.
Outputs of a previously selected client, a whole-checkout uninstall and adoption
of existing files are not implemented. Package and initializer effects can
remain after failure.
Managed tools keep their home directory in machine-local user state;
deleting a checkout leaves it, and any credentials tools saved there, in place.
On Windows each checkout's installations live there too and also remain, and a
package that nests its executable too deeply for the Windows path limit cannot
launch.
These are current limits, not permanent product rules.

## Priorities

Next: qualify the Windows contributor journey on a native host, including fresh
apply, initialization, client MCP launch, verify, unchanged reuse and
meaningful failures. Without a native host, Windows remains unverified;
cross-compiled checks, scripts or records do not substitute for it. Choose
further hosts from contributor need.

Planned: a homepage at `openlune.io/` and documentation at `/docs/`, maintained
here for an identified release or development revision. The
[architecture](ARCHITECTURE.md#website) owns the agreed build direction and proposed hosting.

Later possibilities include adoption, explicit package upgrades,
additional capabilities, per-agent MCP tool selection,
additional credential providers and automations. These are not schema commitments.
Add migration frameworks, supervision or crash recovery only for a concrete use case.

[README.md](README.md) owns user instructions;
[ARCHITECTURE.md](ARCHITECTURE.md) owns technical boundaries;
[AGENTS.md](AGENTS.md) owns contributor working rules.
