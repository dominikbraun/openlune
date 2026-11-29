# Runtime qualification

What was observed in real clients. Only the listed versions, hosts and behavior
are qualified; anything unlisted is unverified. Native configuration support is
not runtime parity.

## Client surfaces

Versions observed on macOS 26.7 arm64. "Linux" is Debian 12, amd64 emulated in
Docker, as root.

| Client surface | Instructions | Agents | Skills | stdio MCP | HTTP MCP | OS credentials |
| --- | --- | --- | --- | --- | --- | --- |
| Copilot CLI | – | 1.0.106-8 | 1.0.106-8 | 1.0.83, 1.0.106-8; Linux 1.0.112 | 1.0.83 | – |
| Copilot Desktop | – | – | – | 1.4.2 | – | 1.4.2 |
| Copilot in JetBrains | – | – | – | – | 1.21.1-261, IntelliJ IDEA 2026.3 | – |
| Claude Code | – | 2.1.323 | – | 2.1.323; Linux 2.1.325 | 2.1.323 | – |
| Codex CLI | – | – | – | 0.171.0-alpha.13 | – | – |
| Antigravity CLI | 1.5.10 | 1.5.10, 1.5.15 | 1.5.10 | 1.5.10, 1.5.16 | 1.5.10 | 1.5.10 |
| Antigravity App | 2.32.2 | 2.32.2 | 2.32.2 | 2.32.2, 2.36.0 | 2.32.2 | 2.32.2 |
| Cursor desktop | 3.30.14 | 3.30.14 | 3.30.14 | 3.30.14 | 3.30.14 | 3.30.14 |

Limits of these observations:

- **stdio MCP.** Tool calls: Copilot CLI 1.0.83, Copilot Desktop, Antigravity
  and Cursor. Named-tool filtering: Copilot CLI 1.0.83 and Antigravity only.
  Copilot CLI 1.0.106-8: configuration discovery only. Claude Code
  and Linux: connection and tool listing only; whether Claude filters is
  unverified.
- **Plain committed entries**, in a clone without OpenLune state: Claude Code
  2.1.323, Copilot CLI 1.0.106-8, Codex CLI and Antigravity CLI 1.5.16 started
  the server and passed variables. No tool calls; other surfaces unverified.
- **HTTP MCP.** Local Streamable HTTP servers only. Claude Code: connection and
  tool listing only. Copilot in JetBrains is the one remote observation: an
  OAuth server was discovered, signed in to and used in chat.
- **Agents.** Copilot CLI: shell, URL fetch and delegation, noninteractive.
  Antigravity CLI: file read and write, shell and delegation; web search
  failed. Claude Code, Copilot CLI 1.0.106-8 and Antigravity CLI 1.5.15: agent
  MCP selection. Cursor: discovery and child invocation only.
- **Skills.** Explicit invocation only; automatic selection and supporting
  scripts are unverified.
- **OS credentials.** macOS Keychain only, including fallback and rotation.
  Secret Service, Windows Credential Manager, locked stores and OS prompts are
  unverified.

## Managed provisioning

| Host | Observed | Not observed |
| --- | --- | --- |
| macOS arm64 | Copilot CLI 1.0.83 and Claude Code 2.1.323: fresh installation, initialization, MCP connection, verify, unchanged reuse, saved launches without mise | – |
| macOS amd64 (GitHub Actions, macOS 15.7.9) | mise acquisition; Node/npm, Python/uv and jq installation; initialization; MCP initialize and tool listing; saved launches and zero-write reuse | Clients, apply/verify, Keychain |
| Linux amd64 (Debian 12, emulated, root) | Acquisition and managed workflows; Copilot CLI 1.0.112 and Claude Code 2.1.325 connected through saved launches | Native hardware, unprivileged user |
| Windows amd64 (GitHub Actions, administrator) | As macOS amd64; installed paths reached 310 characters | Clients, apply/verify, credential store, unprivileged user, WSL |
| Linux arm64 | – | Everything |

## Client behavior to know

Working directory and environment of stdio servers:

- Claude Code 2.1.323, Copilot CLI 1.0.106-8, Codex CLI 0.171.0-alpha.13 and
  Antigravity CLI 1.5.16 start a project server in the directory the client
  was launched in, not the repository root, and find the root's entry from a
  subdirectory. Copilot, Codex and Antigravity resolve a relative `cwd` against
  that directory too. Antigravity App 2.36.0 starts it in `/`.
- Claude Code, Copilot CLI, Antigravity CLI and Antigravity App start the
  server with their own environment besides the entry's `env`. Codex passes
  only what the entry names.
- With the variable unset, Claude Code and Copilot CLI pass `${NAME}` as that
  text; Codex passes nothing.

MCP exposure and agent access:

- Antigravity treats empty `enabledTools` as all tools.
- Claude Code 2.1.323 skips an HTTP entry whose `tools` are a list of names;
  stdio entries with one connect.
- Claude Code: `mcp__<name>__*` in an agent's `tools` reaches only that server;
  `disallowedTools: ["mcp__*"]` on inherited tools leaves no MCP tool listed.
- Copilot CLI 1.0.106-8 names MCP tools `<server>-<tool>`, replacing `.`,
  space, `/` and `@` in the server name with `-` and encoding non-ASCII names
  as Punycode. An agent's `<name>/*` grant uses the configured name; the
  tool-name form grants nothing.
- Antigravity CLI 1.5.15: `inheritMcp: true` with explicit `tools` keeps the
  listed tools and reaches every session server; `false` reaches none. Print
  mode denies MCP calls without a permission rule such as
  `mcp(<server>/<tool>)`.
- Copilot in JetBrains 1.21.1-261 never offers OAuth sign-in when the server
  URL carries a query string the server's resource metadata does not name.

Agent tools and skills:

- Copilot CLI 1.0.106-8 keeps `skill` available to custom agents whatever their
  tool list, including `tools: []`, and has no `write_bash` in noninteractive
  mode.
- Antigravity CLI 1.5.10 has no skill tool: an agent with an explicit tool list
  reaches skills only with `view_file`, and the profile's `skills` field alone
  does not help. `manage_task` stays available when omitted.
- Antigravity CLI 1.5.10 and App 2.32.2 do not expose the declared list, find
  and search tools to custom agents.

Setup:

- Copilot Desktop needs repository trust and **Current checkout**.
- Cursor requires per-project MCP enablement.
- Antigravity App keeps a same-named server from the previous checkout until
  restarted.

## Replay

From the repository root, with Go and the client on PATH. These download and
execute packages, and the last one accesses the current user's credential
store. Skipped checks do not qualify a host.

```sh
OPENLUNE_MISE_INTEGRATION=1 go test ./internal/mise -run TestManagedReleaseIntegration -count=1 -v
OPENLUNE_PROVISION_INTEGRATION=1 go test ./internal/provision -run 'Integration$' -count=1 -v
OPENLUNE_MCP_INTEGRATION=1 go test ./internal/cli -run TestNativeMCPIntegration -count=1 -v
OPENLUNE_CLAUDE_MCP_INTEGRATION=1 go test ./internal/cli -run TestClaudeMCPIntegration -count=1 -v
OPENLUNE_TEST_OS_CREDENTIAL_STORE=1 go test ./internal/credentialstore -run '^TestOSCredentialStore' -count=1 -v
```

On native Windows, set the same variables in PowerShell and also run the
`^TestWindows` tests. For client discovery, apply the
[example](example/README.md) in a fresh repository and invoke its agent, skill
and MCP server explicitly in the client.
