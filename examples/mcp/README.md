# Managed stdio MCP example

This fixture declares Python through mise and uses it to run a small local MCP
probe. The server advertises `runtime`, which reports its executable and version.
Managed installation is currently qualified only on macOS arm64. This is an
example of the tool-list model, not a production restriction to Python.

Build and copy from the OpenLune repository root:

```sh
mcp_root="$(mktemp -d "${TMPDIR:-/tmp}/openlune-mcp.XXXXXX")"
go build -o "$mcp_root/openlune" ./cmd/openlune
cp -R examples/mcp "$mcp_root/project"
cd "$mcp_root/project"
git init -q
"$mcp_root/openlune" plan --client copilot-cli
"$mcp_root/openlune" apply
"$mcp_root/openlune" verify
"$mcp_root/openlune" apply
```

Plan stays offline and shows the fresh recipe as requiring installation. Apply
reviews the declared runtime and command, then mise resolves and installs Python.
Use `--yes` for noninteractive review. Installation downloads mise and Python and
executes backend code. Native publication follows successful installation.
Repeat apply should report zero changes and leave files and installations untouched.
No shared dependency lock is created or required.

The manifest works with either client when exposure is omitted. To require only
the named tool for Copilot, add `tools: [runtime]` to the server declaration. Claude
rejects an explicit list because it has no supported equivalent. Omission exposes
every tool the server advertises, including future additions. Exposure does not
grant agents access to the tool.

To configure both clients in one checkout, use distinct native server names in
separate manifests. Their current native entry formats conflict at the same name.
Use distinct server IDs for independent launch settings. The same ID
can be shared when both clients agree on its saved launch binding.

Start your client from the copied project and follow its folder trust and MCP
approval flow. OpenLune does not start the client. Ordinary model calls may incur
charges. The separate [native check](../../internal/cli/testdata/qualification/README.md)
uses a local model stub instead. Its evidence covers Copilot MCP discovery and
exposure, not general agent behavior or Claude runtime.

The native `.mcp.json` contains a call to the absolute built OpenLune executable.
The local `.openlune/mcp.json` points to saved launch state under
`.openlune/provision/`. Launch reads those records and never resolves or downloads.
Keep the built binary available while the client uses it. Command arguments are
literal and run from the repository root; they are not manifest-relative source
paths. `PYTHONDONTWRITEBYTECODE` is an explicit fixture choice to avoid writes
inside Python's installation. OpenLune checks saved launch metadata, installation
roots and executable paths; it does not audit installed file contents.

Commit `openlune/manifest.yaml` and the script when using
this pattern in a real repository. Keep generated configuration and `.openlune/`
local. Existing unmanaged server entries are preserved, but an entry with the same
name blocks apply, even if it matches. Editing an owned configuration entry blocks
apply. Edits to installed package files can go undetected. Removing a declaration
retains its native entry, local binding; there is no automatic cleanup or
adoption.

Optional initialization is supported; see the [initialization guide](../../README.md#initialization)
and its [qualification evidence](../../internal/initialization/testdata/qualification/README.md).
The separate [managed TypeScript recipe](../../internal/initialization/testdata/qualification/managed/README.md)
provides a runnable initializer check. The [Python/HTTPie recipe](../../internal/provision/testdata/qualification/7b-python.md)
records the earlier Python package check. The [normal-installation checks](../../internal/provision/testdata/qualification/7d-installation.md)
cover the current provisioning workflow.
This example does not declare or qualify a CodeGraph initializer. HTTP MCP,
credentials and agent MCP references remain unimplemented.
Package effects and partially published files may need manual repair after failure.
