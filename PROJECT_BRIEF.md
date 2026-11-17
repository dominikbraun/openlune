# OpenLune product brief

OpenLune is a FOSS CLI for sharing a repository's AI development setup.
Maintainers declare instructions, agents, skills and MCP servers once.
Contributors choose an AI client, review the setup and apply it.

## Contributor outcomes

- Preserve authored content, version requests and explicit tool choices. Use
  native features faithfully; never silently broaden access or substitute intent.
- Make `plan → apply → verify` predictable. Plan previews without execution;
  apply prepares and publishes the reviewed setup; verify checks local
  configuration and prerequisites without claiming actual client discovery.
- Reuse working state. Unchanged apply writes nothing, launch-only edits do not
  reinstall tools, and switching clients does not repeat successful initialization.
- Keep package resolution with mise and discovery, permissions, authentication
  and server lifecycle with the AI client. Contributors should not need to repair
  internal records or learn package-resolution internals for ordinary use.
- Review meaningful changes, commands, declared overrides and effects. Ask again
  only when approved work changes materially. Keep internal details behind
  `--details`, while retaining actionable failures and resource-removal notices.
- Make complexity earn its cost. Restrictions and bookkeeping must protect a
  concrete outcome. Metadata completeness, dependency-graph reproduction and
  collecting qualification records are not product goals.

## Current scope and limits

Local state written before the first release has no compatibility promise.

The `copilot`, `claude-code`, `codex`, `antigravity` and `cursor` targets support
project instructions, custom agents, local skills and stdio or HTTP MCP through
native repository configuration. Codex shares one target across CLI and Desktop.
Copilot shares one target across CLI, Desktop, the native Copilot harness in
VS Code, and Copilot CLI sessions in JetBrains; other IDE execution modes are
outside that claim. Cursor targets the desktop editor. Antigravity shares one
target across its CLI and desktop App; Gemini CLI, consumer Gemini, Gemini Code
Assist and separate Antigravity IDE/extension integrations are outside scope.
Native interfaces and runtime qualification are distinct: see the existing
[agent references](internal/adapter/testdata/compatibility/README.md) and
[MCP qualification guide](internal/adapter/testdata/mcp-shared/README.md).

Agents preserve native model and effort requests where representable. Codex and
Cursor agents inherit their parent tool surface and reject explicit tool
restrictions. Antigravity custom profiles support portable file read, find, search
and write selections through documented native tools. Copilot, Claude Code and
Antigravity also map web fetch, web search, shell execution and agent delegation.
Antigravity models use native tiers, with no independent effort setting; its
mandatory collaboration tool remains available. Antigravity rejects
empty MCP exposure because its native empty allowlist exposes all tools.
Concrete capability limits fail before preparation or publication.
Compatible MCP declarations share native entries where clients use the same path.
MCP installation and direct initialization are reused across all clients. HTTP
connections and sign-in belong to the client; successful apply does not depend on
authentication or start MCP servers. Local stdio servers can source named
credentials from the contributor's OS credential store or the launching client's
environment without storing their values in generated configuration or OpenLune
state. Contributors set and delete credentials independently of repository setup;
all clients and checkouts reuse the same per-user names.

Managed provisioning is implemented for macOS arm64, Linux amd64 and Windows
amd64. Windows still needs native runtime and client qualification; the
[qualification guide](internal/provision/testdata/qualification/README.md) owns
observed results and replay instructions.

OpenLune protects unmanaged configuration and local edits. Removal and adoption
are not implemented: removed resources retain their outputs and may remain
discoverable. Package and initializer effects can remain after failure. These
are current limits, not permanent product rules.

## Priorities

Next: qualify the Windows contributor journey on a native host, including fresh
apply, initialization, client MCP launch, verify, unchanged reuse and
meaningful failures. Choose further hosts from contributor need.

Planned: a homepage at `openlune.io/` and documentation at `/docs/`, maintained
here for an identified release or development revision. The
[architecture](ARCHITECTURE.md#website) owns the agreed build direction and proposed hosting.

Later possibilities include removal/adoption, explicit package upgrades,
additional capabilities, scoped instructions, agent MCP access,
additional credential providers and automations. These are not schema commitments.
Add migration frameworks, supervision or crash recovery only for a concrete use case.

[README.md](README.md) owns user instructions;
[ARCHITECTURE.md](ARCHITECTURE.md) owns technical boundaries;
[AGENTS.md](AGENTS.md) owns contributor working rules.
