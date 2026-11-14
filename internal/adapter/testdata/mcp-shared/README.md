# Shared MCP entry evidence

Reviewed on 2026-11-14. Both adapters render inherited exposure as one project
`.mcp.json` entry with `type: stdio`, the prepared OpenLune launcher, literal
launcher arguments and `tools: ["*"]`.

The [Copilot CLI reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#local-server-configuration-fields)
documents `stdio` and `local` as equivalent process transports and requires a
`tools` list. The [loading priority reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#mcp-server-loading-priority)
documents workspace discovery, folder trust and precedence over user configuration.
Additional configuration and plugins can take precedence over workspace entries.

The [Claude MCP reference](https://code.claude.com/docs/en/mcp#project-scope)
documents project `.mcp.json` and stdio configuration. It does not document
`tools` as an exposure filter. The installed client's public `mcp get` command
accepted the additional `tools: ["*"]` field in the isolated check below.
This field supplies Copilot's all-tools selection; OpenLune does not interpret it
as a Claude filter. Claude continues to reject explicit exposure declarations
because no supported per-server allowlist has been established.
Claude local-scope configuration can override project entries; project entries
can override user-scope configuration. Trust, approvals, managed settings and
invocation options still control client discovery and execution.

## Actual Claude parser and connection check

Claude Code 2.1.323 on macOS arm64 loaded this entry from a temporary project:

```json
{
  "mcpServers": {
    "openlune-shared-check": {
      "type": "stdio",
      "command": "/usr/bin/python3",
      "args": ["<temporary-project>/smoke.py"],
      "tools": ["*"]
    }
  }
}
```

The smoke server was copied unchanged from `smokeMCPServer` in
`internal/cli/mcp_integration_test.go`. `HOME` and `CLAUDE_CONFIG_DIR` pointed
at separate temporary directories; automatic updates and nonessential traffic
were disabled. No contributor configuration was used or changed.
`claude mcp get openlune-shared-check` first reported project scope and pending
approval, with the expected stdio command and arguments. With the temporary
project trusted and its server approved in the isolated client configuration,
the same public command reported `Status: ✔ Connected`.
The recorded [server transcript](claude-code-2.1.323.jsonl) contains launch,
initialize and tools/list. No model request or tool invocation was made.
The health check established acceptance and connection, not model-visible tool
availability, effective filtering, or full client workflow qualification.

The adapters' offline tests check exact inherited entry agreement and preserve
Copilot explicit and empty filters and Claude explicit-filter rejection.
Application tests cover both client orders, repeat apply, shared launch updates,
and upgrades from previous owned entries. Existing unmanaged or locally edited
entries remain protected. Removed declarations and old native names retain their
claims and bytes. Restore retained declarations before changing shared bindings.
This evidence does not qualify arbitrary versions or exposure filters at runtime.

## Actual Copilot workspace discovery check

GitHub Copilot CLI `1.0.106-8` inspected the same temporary project's common entry
using `copilot mcp get openlune-shared-check --json`. The temporary directory was
initialized as a Git repository and trusted only in a separate fake Copilot home,
following the existing integration fixture. The process disabled automatic
updates, telemetry and online behavior with the fixture's environment settings.
The [reported configuration](copilot-cli-1.0.106-8.json) includes `type: stdio`,
`tools: ["*"]`, the expected command and arguments, `source: workspace`, the
project `.mcp.json` path and `enabled: true`. The command exited successfully.
No server connection, model request, or tool invocation is claimed by this
Copilot configuration inspection. It demonstrates native discovery and common
format acceptance, separately from the earlier MCP runtime qualification.

## Linux managed connection check

On 2026-11-14, Claude Code 2.1.325 connected through the OpenLune-generated
inherited-exposure entry on Debian 12 amd64 under Rosetta emulation. A fresh
managed Python 3.13.9 installation and initializer completed first; the acquired
mise directory was removed before `claude mcp get smoke`. The public health
command reported Connected and the server recorded initialize/tools/list through
OpenLune's saved managed launch. Verify and zero-write unchanged apply passed.
No model request or MCP tool invocation occurred; model-visible availability is
not established. The [increment 9 evidence](../../../provision/testdata/qualification/increment9/README.md)
contains the replay script, command output, transcript, environment and limits.

The same record includes Copilot CLI 1.0.112's actual Linux MCP launch with a
local model stub and explicit exposure. This evidence is bounded to the recorded
Debian container, emulated CPU context and client versions; it does not qualify
hardware-native amd64, all distributions or other resource families.
