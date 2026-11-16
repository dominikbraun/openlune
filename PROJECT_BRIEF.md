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

Copilot CLI and Claude Code support project instructions, agents, local skills
and stdio or HTTP MCP servers. Agents can request portable file capabilities and
client-specific native tools, models and effort. MCP installation and direct
initialization are implemented. Compatible MCP declarations can share a native
entry across clients. HTTP connections and browser sign-in belong to the client;
successful apply does not depend on authentication or start MCP servers. Local
stdio servers can source named credentials from the contributor's OS credential
store or the launching client's environment without storing their values in
generated configuration or OpenLune state. Contributors set and delete named
credentials independently of repository setup; both clients and all checkouts
reuse the same per-user names.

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
apply, initialization, both clients' MCP launch, verify, unchanged reuse and
meaningful failures. Choose further hosts from contributor need.

Planned: a homepage at `openlune.io/` and documentation at `/docs/`, maintained
here for an identified release or development revision. The
[architecture](ARCHITECTURE.md#website) owns the agreed build direction and proposed hosting.

Later possibilities include removal/adoption, explicit package upgrades,
additional clients and capabilities, scoped instructions, agent MCP access,
additional credential providers and automations. These are not schema commitments.
Add migration frameworks, supervision or crash recovery only for a concrete use case.

[README.md](README.md) owns user instructions;
[ARCHITECTURE.md](ARCHITECTURE.md) owns technical boundaries;
[AGENTS.md](AGENTS.md) owns contributor working rules.
