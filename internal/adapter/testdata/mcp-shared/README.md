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

## Native references

The [Copilot CLI reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#local-server-configuration-fields)
documents stdio configuration and its required tools list. Its
[loading priority reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#mcp-server-loading-priority)
describes workspace discovery and precedence.

The [Claude MCP reference](https://code.claude.com/docs/en/mcp#project-scope)
documents project `.mcp.json`, but does not define `tools` as an exposure filter.
Acceptance of the shared all-tools field does not establish a Claude allowlist.
The [architecture](../../../../ARCHITECTURE.md#installation-and-launch) owns
OpenLune's exposure and shared-entry behavior.
