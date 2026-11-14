# Increment 3c qualification evidence

Checked 2026-11-12 on macOS arm64 with Go 1.27.3. The native check passed with
GitHub Copilot CLI **1.0.83** and managed Python **3.13.9**, using digest-verified
mise **2026.11.6**. A fresh CLI apply, actual client discovery/launch and unchanged
repeat apply completed end to end. This evidence covers that specific MCP context.
It does not qualify instructions, custom agents, model/effort settings or Claude.

This run used the earlier inventory-based launch validation; it does not qualify
later record formats. See the [increment 8 checks](../../../provision/testdata/qualification/increment8/README.md)
and [shared MCP evidence](../../../adapter/testdata/mcp-shared/README.md) for later
workflow and native-client checks. Their scopes differ from this smoke test.

## Reproduce

Install Copilot CLI and run from the repository:

```sh
OPENLUNE_MCP_INTEGRATION=1 go test -v ./internal/cli -run '^TestNativeMCPIntegration$' -count=1
```

The test downloads and executes mise/backend/runtime code. Ordinary tests skip it
and need no network, client or paid provider. Each real check starts with a fresh
temporary repository, fake home and repository-local tool store. No existing tool
installation or OpenLune lock is imported. The check builds a durable temporary
OpenLune binary and initializes a temporary Git repository for native discovery.

The server recipe declares one mise requirement, `python` at `3.13.9`, and launches
`python3` with a temporary smoke script. It explicitly sets
`PYTHONDONTWRITEBYTECODE=1`. This is fixture data, with no production special case.
The server advertises `visible` and `hidden_probe_tool`; the manifest requires
`tools: [visible]`.

The client uses `COPILOT_HOME` in the fake home, with only the temporary repository
in its `trustedFolders` setting. It receives `COPILOT_OFFLINE=true`, a local
OpenAI-compatible provider stub and no inherited authentication credentials.
The successful command is:

```text
copilot --no-auto-update --disable-builtin-mcps --no-custom-instructions --no-ask-user -p "Reply with the smoke result without calling tools."
```

The explicit auto-update setting selected the installed client's bundled 1.0.83
release. The normal home-backed launcher can select a different cached release;
the version recorded here comes from the same isolated environment as the test.
No user configuration, token, model account or paid model call is used. The local
provider returns one fixed response. The test does not ask the model to invoke an
MCP tool or infer enforcement from the response text.

## Observed outcomes

- Offline plan reported the fresh recipe unresolved, before any managed download.
- Apply acquired verified mise, resolved the independent recipe, reviewed its
  concrete native lock, installed Python and published the shared lock, local
  launch map, native `.mcp.json` entry and ownership. The native entry calls the
  built OpenLune executable with `mcp run --root ... --server smoke`.
- The managed mise directory was moved out of the repository before starting
  Copilot. Native launch, repeat apply and verify all worked without that binary.
- Copilot discovered the generated project entry and launched the server through
  OpenLune. The server recorded `sys.executable` beneath the repository's managed
  installation directory and Python 3.13.9. It received `initialize` and
  `tools/list` requests, and returned both advertised tools.
- The captured local-provider request contained `visible` and omitted
  `hidden_probe_tool`. This directly checks the native exposure list reaching the
  model request in the recorded context. The provider received one request and
  returned the fixed response. No MCP tool was invoked.
- Repeat apply reported zero configuration changes. Repository and private-store
  paths, modes, sizes and nanosecond modification times stayed unchanged. Managed
  launch validation also checked the full installed-file hashes. Verify passed.

The final recorded run passed in about 36 seconds. Existing 3b evidence separately
covers Node/Python/CodeGraph together and native jq. This Python smoke server does
not extend those package/backend claims to other combinations.

## Offline coverage and limits

Focused tests cover strict MCP declarations, multiple requirements and servers,
independent/shared locks, stable IDs and native names, literal arguments/env,
external prerequisites and environment inheritance, exposure inheritance/rejection,
and saved launch without manifest loading or executable acquisition.

They also cover JSON entry collisions, identity changes, missing/edited entries,
duplicate JSON members, retained resources, unrelated settings and large JSON
numbers. They check refusal at both reviews, resolution/installation failures,
changes during review or installation, missing executables, and unchanged reuse
without writes. Existing writer tests cover partial publication and manual repair.

Claude's MCP format is checked against its official documentation and by offline
tests only; no Claude binary is installed for this check. Explicit per-server
exposure is rejected for Claude. Empty exposure remains unqualified for both.
The Copilot check uses a controlled project-root prompt session and a local model
stub. It does not qualify account policy, other client versions, subagents,
alternate working directories, paid providers, initialization or HTTP transport.

## Native format sources

- [Copilot MCP configuration](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-mcp-servers)
- [Copilot command and workspace loading reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference)
- [Claude MCP project scope and stdio configuration](https://code.claude.com/docs/en/mcp)

Live documentation was checked on 2026-11-12 and may describe newer releases.
The observed client version and execution context above define the runtime claim.
