# Shared MCP entry qualification

Checked 2026-11-14 on macOS arm64, using temporary projects and isolated client
homes without contributor credentials.

| Client | Result |
| --- | --- |
| Claude Code 2.1.323 | Accepted the shared stdio entry, including `tools: ["*"]`. After project approval, `claude mcp get` reported Connected and the fixture recorded initialize/tools/list. |
| Copilot CLI 1.0.106-8 | `copilot mcp get --json` discovered the entry as enabled workspace configuration with the expected launcher and arguments. This check did not connect to the server. |

No model request or tool invocation was made. These checks establish acceptance
for the recorded versions, not model-visible availability or effective filtering.
The smoke server is `smokeMCPServer` in `internal/cli/mcp_integration_test.go`.
Linux managed-client results and replay instructions are in the
[provisioning qualification guide](../../../provision/testdata/qualification/README.md).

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
