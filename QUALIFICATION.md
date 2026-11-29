# Runtime qualification

These observations qualify only the listed versions, hosts and behavior; native
configuration support is not runtime parity. Unlisted surfaces and versions are
unverified.

## Client surfaces

macOS observations used 26.7.3, except Copilot Desktop credentials (26.7.2)
and Copilot CLI/Claude stdio MCP (OS version unrecorded). Copilot Desktop used
runtime `1.0.106-8.unstable.r43566476370.g869eef3`. Linux observations used
Debian 12 under Rosetta amd64 emulation in Docker, as root.

| Client surface | Instructions | Agents | Skills | stdio MCP | HTTP MCP | OS credentials |
| --- | --- | --- | --- | --- | --- | --- |
| Copilot CLI | unverified | 1.0.106-8 / macOS arm64 | 1.0.106-8 / macOS arm64 | 1.0.83, 1.0.106-8 / macOS arm64; 1.0.112 / Linux amd64 (emulated, root) | 1.0.83 / macOS arm64 | unverified |
| Copilot Desktop | unverified | unverified | unverified | 1.4.2 / macOS arm64 | unverified | 1.4.2 / macOS arm64 |
| Copilot in JetBrains | unverified | unverified | unverified | unverified | 1.21.1-261 / IntelliJ IDEA 2026.3 / macOS arm64 | unverified |
| Claude Code | unverified | 2.1.323 / macOS arm64 | unverified | 2.1.323 / macOS arm64; 2.1.325 / Linux amd64 (emulated, root) | 2.1.323 / macOS arm64 | unverified |
| Codex | unverified | unverified | unverified | CLI 0.171.0-alpha.13 / macOS arm64 | unverified | unverified |
| Antigravity CLI | 1.5.10 / macOS arm64 | 1.5.10, 1.5.15 / macOS arm64 | 1.5.10 / macOS arm64 | 1.5.10, 1.5.16 / macOS arm64 | 1.5.10 / macOS arm64 | 1.5.10 / macOS arm64 |
| Antigravity App | 2.32.2 / macOS arm64 | 2.32.2 / macOS arm64 | 2.32.2 / macOS arm64 | 2.32.2, 2.36.0 / macOS arm64 | 2.32.2 / macOS arm64 | 2.32.2 / macOS arm64 |
| Cursor desktop | 3.30.14 / macOS arm64 | 3.30.14 / macOS arm64 | 3.30.14 / macOS arm64 | 3.30.14 / macOS arm64 | 3.30.14 / macOS arm64 | 3.30.14 / macOS arm64 |

### Outcomes and limits

- Copilot CLI 1.0.83: stdio discovery, connection, tool invocation, inherited
  environment and named-tool filtering; 1.0.106-8: configuration discovery only.
  Linux Copilot and both Claude versions: connection and tool listing only.
  Claude accepted the shared all-tools entry; effective filtering is unverified.
- Claude Code 2.1.323: connection to a local Streamable HTTP server and tool
  listing only; remote servers, OAuth and tool calls are unverified.
- Copilot CLI 1.0.83: a local Streamable HTTP server whose entry has no `tools`
  connected and its tool reached the model request; 1.0.106-8 reports such an
  entry as all tools without a connection. Remote servers, OAuth, HTTP tool
  calls and the Desktop and VS Code surfaces are unverified.
- Copilot in JetBrains (plugin 1.21.1-261): a workspace HTTP entry for a remote
  server with OAuth was discovered, asked for sign-in and became ready after
  the browser sign-in, and its tools worked in a chat session. The tools
  called, the model and tool filtering are unrecorded.
- Copilot Desktop: fresh repository stdio discovery and invocation with
  inherited environment; Keychain-backed GitHub invocation without an inherited
  credential source or OS prompt.
- Antigravity CLI/App: instructions, custom-agent body and explicit skill
  invocation; stdio and local Streamable HTTP calls with named-tool filtering;
  Keychain fallback and rotation to an empty value on next launch. CLI also
  preserved first-present environment precedence, including empty values.
- Antigravity CLI agents (web/shell/delegation with Gemini 3.8 Flash High): file
  read, file write, shell execution and child delegation succeeded; an empty
  profile could not read. Web search failed with `no summary returned from
  GenerateContent`; deprecated `read_url_content` had no effect and was
  unavailable. `manage_task` remained available despite omission. App tool
  execution beyond the reported limits, other permission modes, branch/share
  workspaces and remaining lifecycle operations are unverified.
- Copilot CLI agents: shell execution, URL fetch and child delegation succeeded
  with Sonnet 5.5 in noninteractive mode. Interactive shell input, PowerShell
  and web search are unverified.
- Agent MCP selection, each agent run as a child and, for Copilot and
  Antigravity, directly, with a stdio probe server per name. Claude Code 2.1.323
  (Sonnet 5.5): `mcp__<name>__*` in `tools` reached only that server;
  `disallowedTools: ["mcp__*"]` on inherited tools left no MCP tool listed or
  searchable, a blind call untried. Copilot CLI 1.0.106-8 (Sonnet 5.5):
  `<name>/*` reached only that server and matched the configured name,
  including names with `.`, space, `/`, `@` and non-ASCII letters; two names
  with the same tool-name form are unverified. Antigravity CLI 1.5.15, model
  unrecorded: `inheritMcp: true` with explicit `tools` kept the listed tools
  and reached every session server; `false` reached none, also on inherited
  tools. Antigravity App is unverified.
- Copilot CLI skills: explicit invocation from `.github/skills` by custom agents
  in noninteractive mode, default model unrecorded.
- Cursor: instructions, agent discovery and child invocation, explicit skill
  invocation, stdio and local Streamable HTTP calls, environment fallback and
  Keychain rotation to empty after native Reload. Tool inheritance, model/effort
  resolution, filtering and explicit empty environment precedence are
  unverified.
- Plain stdio entries of a committing repository, in a clone without OpenLune
  state: Claude Code 2.1.323 (`mcp list` and print mode), Copilot CLI
  1.0.106-8, Codex CLI 0.171.0-alpha.13 and Antigravity CLI 1.5.16 (print
  mode) started the committed entries. A set variable reached the server
  through `${NAME}` in Claude Code and Copilot, also under a different target
  name, and through `env_vars` in Codex. With the variable unset, Claude Code
  and Copilot passed the reference text itself and Codex passed nothing.
  Antigravity's entry names no variable; the server received one set for the
  CLI under its own name. Every CLI started the server in the directory it was
  launched in, also from a subdirectory, where it still found the root's
  entry. Antigravity App 2.36.0 started a server in `/` with the App's own
  environment; the entry whose argument is a path inside the repository did
  not start. Tool calls, Cursor, Copilot Desktop, Codex Desktop and other
  hosts are unverified; the model was a local stub except for Antigravity.
- Skills qualify explicit invocation only; automatic selection and
  supporting-script execution are unverified. Codex CLI/Desktop and Copilot in
  VS Code runtime behavior are unverified.
- HTTP observations cover local endpoints only, except the remote OAuth
  sign-in with Copilot in JetBrains; remote OAuth is otherwise unverified.
  Linux Secret Service, Windows Credential Manager, locked/denied stores, OS
  prompts and unattended credential access are unverified.

## Managed provisioning

| Host | Observed outcome and limits |
| --- | --- |
| macOS arm64 | Copilot CLI 1.0.83 and Claude Code 2.1.323: fresh installation, initialization, MCP connection, verify and unchanged reuse. Saved launches/reuse worked without mise; missing prerequisites failed without reinstalling. OS version unrecorded. |
| macOS amd64 | GitHub Actions `macos-15-intel` runner, image `macos-15` 20260824.0482.1, macOS 15.7.9 (24G830), Go 1.27.3: mise acquisition; Node/npm, Python/uv and native jq installation; TypeScript initialization; MCP initialize and tool listing against a provisioned server; saved launches and zero-write reuse without mise; missing installation roots rejected. Clients, apply/verify and the Keychain credential store unverified. |
| Linux amd64 | Debian 12 under Rosetta amd64 emulation in Docker, root only: acquisition and managed workflows; Copilot CLI 1.0.112 and Claude Code 2.1.325 connected through saved launches. Hardware-native and unprivileged execution unverified. |
| Windows amd64 | GitHub Actions `windows-2025-vs2026` image 20261116.315.1 as administrator, Go 1.27.3: mise acquisition; Node/npm, Python/uv and native jq installation; TypeScript initialization; MCP initialize and tool listing against a provisioned server; saved launches and zero-write reuse without mise; missing installation roots rejected. Installed paths reached 310 characters. Clients, apply/verify, OS credential store, unprivileged execution and WSL interoperability unverified. |

## Client behavior to know

- Copilot Desktop needs repository trust and **Current checkout**.
- Cursor requires per-project MCP enablement.
- Antigravity App retains a same-named server from the previous checkout until
  restarted.
- Antigravity treats empty `enabledTools` as all tools; OpenLune reports an
  empty MCP tool list for Antigravity as a deviation.
- Antigravity CLI 1.5.10 and App 2.32.2 do not expose the declared list, find
  and search tools to custom agents.
- Claude Code 2.1.323 skips an HTTP MCP entry whose `tools` are a list of
  names; stdio entries with one connect.
- Copilot in JetBrains 1.21.1-261 never offers the OAuth sign-in when the
  server URL carries a query string that the server's resource metadata does
  not name, such as `?tools=all`; the server stays at "Sign in required".
- Copilot CLI 1.0.106-8 has no `write_bash` in noninteractive mode, even when
  explicitly selected.
- Copilot CLI 1.0.106-8 keeps `skill` available to custom agents whatever their
  tool list, including `tools: []`.
- Copilot CLI 1.0.106-8 names MCP tools `<server>-<tool>`, replacing `.`,
  space, `/` and `@` in the server name with `-` and encoding non-ASCII names
  as Punycode. An agent's `<name>/*` grant still uses the configured name; the
  tool-name form grants nothing.
- Antigravity CLI 1.5.15 denies MCP calls in print mode without a permission
  rule such as `mcp(<server>/<tool>)`.
- Claude Code 2.1.323, Copilot CLI 1.0.106-8, Codex CLI 0.171.0-alpha.13 and
  Antigravity CLI 1.5.16 start a project stdio server in the directory the
  client was launched in, not in the repository root. Copilot, Codex and
  Antigravity resolve a relative `cwd` of the entry against that directory
  too. Antigravity App 2.36.0 starts it in `/`.
- Claude Code 2.1.323 and Copilot CLI 1.0.106-8 pass `${NAME}` as that text
  when the variable is unset; Claude Code's `mcp list` warns about it.
- Claude Code 2.1.323, Copilot CLI 1.0.106-8, Antigravity CLI 1.5.16 and
  Antigravity App 2.36.0 start a stdio server with their own environment
  besides the entry's `env`, so a variable reaches the server under its own
  name without a reference. Codex CLI 0.171.0-alpha.13 passed only what the
  entry names.
- Antigravity CLI 1.5.10 has no skill tool: a custom agent with an explicit tool
  list reaches skills only with `view_file`. The profile's `skills` field alone,
  by name or path, did not make a skill reachable.

## Replay

From the repository root with Go and the corresponding client on PATH.
Integration commands download and execute packages; OS-store replay accesses the
current user's store. Client versions can differ in isolated homes; use the
reported version.

```sh
OPENLUNE_MISE_INTEGRATION=1 go test ./internal/mise -run TestManagedReleaseIntegration -count=1 -v
OPENLUNE_PROVISION_INTEGRATION=1 go test ./internal/provision -run 'Integration$' -count=1 -v
OPENLUNE_MCP_INTEGRATION=1 go test ./internal/cli -run TestNativeMCPIntegration -count=1 -v
OPENLUNE_CLAUDE_MCP_INTEGRATION=1 go test ./internal/cli -run TestClaudeMCPIntegration -count=1 -v
OPENLUNE_TEST_OS_CREDENTIAL_STORE=1 go test ./internal/credentialstore -run '^TestOSCredentialStore' -count=1 -v
```

Set `OPENLUNE_MCP_EXTERNAL=1` with the Copilot command to use external Python.
`OPENLUNE_TEST_MISE_BINARY` optionally supplies a digest-verified mise
executable.

On native Windows amd64 with Go, Git and clients on PATH, use PowerShell.
Node on PATH enables batch argument checks; Developer Mode or symlink privilege
enables link checks:

```powershell
go test ./internal/processcommand ./internal/externalcommand ./internal/processenv -count=1 -v
go test ./internal/cli ./internal/state ./internal/manifest ./internal/initialization ./internal/provision ./internal/mise -run '^TestWindows' -count=1 -v
$env:OPENLUNE_MISE_INTEGRATION = '1'
$env:OPENLUNE_PROVISION_INTEGRATION = '1'
$env:OPENLUNE_MCP_INTEGRATION = '1'
$env:OPENLUNE_CLAUDE_MCP_INTEGRATION = '1'
go test ./internal/mise ./internal/provision ./internal/cli -run 'Integration$' -count=1 -v
$env:OPENLUNE_TEST_OS_CREDENTIAL_STORE = '1'
go test ./internal/credentialstore -run '^TestOSCredentialStore' -count=1 -v
```

Unix-only fixtures are skipped on Windows with reasons. The client MCP and
credential-store commands remain unverified on native Windows. Skipped checks do
not qualify a host.

For manual client discovery, apply the [example](example/README.md) in a fresh
repository, open it in the client, select `reviewer` and explicitly invoke
`repository-notes` (for example, `/repository-notes`). Confirm the authored
guidance enters the conversation. For MCP, invoke `runtime`; for credentials,
set a named secret with `openlune secret set NAME`, reference it through
`envFrom` and relaunch the server. These steps do not qualify HTTP or tool
filtering without a suitable server and allowed/hidden tool calls. For plain
entries, commit the generated files of a manifest with `commit`, clone the
repository and launch the client in the clone and in a subdirectory, with a
server that reports its working directory and environment.
