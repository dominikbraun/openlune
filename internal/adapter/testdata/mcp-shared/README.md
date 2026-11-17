# Shared MCP entry qualification

Checked 2026-11-14 on macOS arm64, using temporary projects and isolated client
homes without contributor credentials.

| Client | Result |
| --- | --- |
| Claude Code 2.1.323 | Accepted the shared stdio entry, including `tools: ["*"]`. After project approval, `claude mcp get` reported Connected and the fixture recorded initialize/tools/list. |
| Copilot CLI 1.0.106-8 | `copilot mcp get --json` discovered the entry as enabled workspace configuration with the expected launcher and arguments. This check did not connect to the server. |

Those checks made no model request or tool invocation. They establish acceptance
for the recorded versions, not model-visible availability or effective filtering.
The smoke server is `smokeMCPServer` in `internal/cli/mcp_integration_test.go`.
Linux managed-client results and replay instructions are in the
[provisioning qualification guide](../../../provision/testdata/qualification/README.md).

## Expanded Copilot discovery and launch

Checked 2026-11-16 on macOS arm64 using a temporary checkout, isolated home and
external Python. Copilot CLI reported **1.0.83** in that isolated environment.
`TestNativeMCPIntegration` completed fresh file-based discovery, initialize,
tools/list and a successful tools/call through the OpenLune launcher. The tool
returned a nonsecret inherited `envFrom` value; explicit exposure included
`visible` and excluded `hidden_probe_tool`. The local model stub received two
requests; no paid model call or manual MCP registration was used. Unchanged apply
and offline verify made no writes. This external-command check does not qualify
new managed package acquisition or desktop/IDE discovery.

Replay: `OPENLUNE_MCP_INTEGRATION=1 OPENLUNE_MCP_EXTERNAL=1 go test ./internal/cli -run '^TestNativeMCPIntegration$' -count=1 -v`.
Omit `OPENLUNE_MCP_EXTERNAL` to include the existing managed Python installation.
The test also checks root-file precedence with both Copilot files and discovery
from `.github/mcp.json` alone. Installed-client versions can differ between the
contributor's home and the isolated home; use the version printed by the test.

The adapter emits the same named entry in `.mcp.json` and `.github/mcp.json`.
[Copilot CLI repository discovery](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-mcp-servers#adding-per-repository-mcp-servers)
defines root-file precedence for matching names. The
[VS Code native harness](https://code.visualstudio.com/docs/agents/reference/mcp-configuration)
uses root `mcpServers`; the
[JetBrains Copilot CLI-session interface](https://github.blog/changelog/2026-07-07-codex-as-agent-provider-and-agentic-enhancements-in-jetbrains-ides/)
documents `.github/mcp.json`. Desktop and IDE fresh discovery, actual HTTP calls,
credential-store access and feature parity remain unverified except for the
separate observations below. Trust, enablement, checkout/worktree selection,
plugin mode/version, executable environment, OS-store access and HTTP sign-in
must be distinguished when investigating failures.

On macOS 26.7.3 arm64, Copilot Desktop 1.4.2 (runtime
`1.0.106-8.unstable.r43566476370.g869eef3`) discovered a freshly applied disposable
Git repository after repository trust approval and selecting **Current checkout**.
Both native files were generated once; no `/mcp add`, settings copy or manual
server registration was used. The stable absolute OpenLune launcher started
external `/usr/bin/python3`; one successful `visible` tools/call returned a fixed
probe result. The server confirmed a nonempty `envFrom` value inherited from
`HOME` without recording its value. Offline verify passed afterward. The initial
untrusted plain-folder session did not establish discovery; trust and repository
selection were prerequisites. HTTP, new agents/skills and IDE execution remain
unverified by this check.

## OS credential references

Checked 2026-11-15 on macOS 26.7.2 arm64 with Go 1.27.3 and Copilot desktop
1.4.2 (SDK runtime 1.0.106-8.unstable.r43566476370.g869eef3). After setting a
named Keychain credential through OpenLune's hidden terminal prompt and applying
`secret:github-token`, a normal desktop quit/relaunch used the registered OpenLune
MCP entry and completed GitHub `get_me`. The Copilot process and its actual
OpenLune launcher lacked the corresponding inherited environment source. The
native entry retained its launcher-only shape; generated configuration and
OpenLune state contained no credential value. No OS access or unlock UI appeared.

A disposable nonsecret Keychain entry separately passed missing lookup, set,
replacement, Unicode/newline preservation, empty value, deletion and cleanup.
On 2026-11-16, native regression checks also confirmed distinct literal names
containing quotes or backslashes, including encoding-prefix lookalikes, through
set, lookup, replacement and deletion.
Replay with `OPENLUNE_TEST_OS_CREDENTIAL_STORE=1 go test ./internal/credentialstore -run '^TestOSCredentialStore' -count=1 -v`;
the opt-in test accesses the current user's native store using a unique name.
Hidden terminal input also restored terminal modes after Ctrl-C and SIGTERM
without storing the interrupted value.

Linux Secret Service and Windows Credential Manager compiled but were not run
natively. Locked/denied stores, OS prompt handling and unattended access remain
unverified; these checks do not establish those behaviors or Claude desktop
credential access.

## Antigravity CLI and App discovery and calls

Checked 2026-11-17 on macOS 26.7.3 arm64 with Antigravity CLI 1.5.10 and App
2.32.2. Both discovered applied workspace `.agents/mcp_config.json` without
copying settings or manually registering servers, completed named stdio calls
through the stable OpenLune launcher and local Streamable HTTP calls, and
rejected hidden tools with native `invalid_args`. A hidden-tool call against a
native `enabledTools: []` entry succeeded; OpenLune rejects that explicit empty
exposure because the native allowlist exposes all tools.

CLI checks confirmed that the first present environment source wins, including
an empty value, and missing sources fall through. Both surfaces resolved a
synthetic OS-store credential with the preceding environment source unset.
Rotating that credential to an empty value changed the next-launch tool result
without reapply; only presence/empty flags were observed, with no credential
values logged. When switching projects, the App initially reused a same-named
server from the earlier checkout until a normal quit/relaunch; root-specific
launch logs then confirmed the intended checkout for fallback and rotation.

Remote OAuth, other operating systems and client versions, locked or denied
credential stores, OS prompts, other permission modes and unattended access
remain unverified.

## Cursor desktop discovery and calls

Checked 2026-11-17 with Cursor 3.30.14 desktop editor on macOS 26.7.3 arm64.
One apply generated project `.cursor/mcp.json`; Cursor discovered all three
entries without settings copies or manual registration. They initially required
native per-project enablement. Root-specific probe logs recorded successful
stdio calls through the stable OpenLune launcher and a local Streamable HTTP
call. The environment-backed server resolved its ordered missing-source-to-`HOME`
fallback without logging the value.

A separate server resolved the approved synthetic OS-store credential while its
preceding environment source was absent. After rotation to an empty credential,
Cursor's native server Reload started a new launcher and the next actual call
reported the empty value without reapply. Only presence/empty flags were recorded.
Remote OAuth, exposure filtering, explicit empty environment precedence, locked
or denied stores, OS prompts, other versions and operating systems, CLI and cloud
execution remain unverified by these checks.

## Native references

The [Copilot CLI reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#local-server-configuration-fields)
documents stdio configuration and its required tools list. Its
[loading priority reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#mcp-server-loading-priority)
describes workspace discovery and precedence.

The [Claude MCP reference](https://code.claude.com/docs/en/mcp#project-scope)
documents project `.mcp.json`, but does not define `tools` as an exposure filter.
Acceptance of the shared all-tools field does not establish a Claude allowlist.

The [Codex MCP reference](https://learn.chatgpt.com/docs/extend/mcp?surface=cli)
defines trusted project `.codex/config.toml`, shared by CLI and Desktop,
`mcp_servers` tables, stdio and Streamable HTTP transports, and `enabled_tools`
exposure allowlists. Codex discovery, tool calls, HTTP authentication and
credential access through either launching surface remain unverified.

The [Antigravity MCP reference](https://antigravity.google/docs/mcp/) and
[discovery reference](https://antigravity.google/docs/customization-discovery/)
define shared CLI/App `.agents/mcp_config.json` with `mcpServers`, saved stdio
commands, Streamable HTTP `serverUrl` endpoints and `enabledTools` exposure
lists. `httpUrl` is not supported. The
[CLI changelog](https://antigravity.google/docs/changelog/) documents native
comments, trailing commas and UTF-8 BOM parsing. Qualify CLI and App independently;
file generation alone does not establish discovery or successful connections.

The [Cursor MCP reference](https://cursor.com/docs/mcp) defines desktop project
`.cursor/mcp.json`, stdio commands and Streamable HTTP `url` entries. Native
enablement and approval remain client-owned; project configuration provides no
documented per-server tool exposure allowlist.

The [architecture](../../../../ARCHITECTURE.md#installation-and-launch) owns
OpenLune's exposure and shared-entry behavior.
