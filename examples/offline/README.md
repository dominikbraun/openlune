# Offline configuration example

This directory is a complete example repository with project instructions and a
reviewer agent. The default manifest is `openlune/manifest.yaml`, with all source
files beneath that directory. `openlune/instructions-only.yaml` contains just
project instructions. OpenLune keeps source text unchanged and does not evaluate
includes or commands.

The [skills example](../skills/README.md) demonstrates local skills with supporting
files and executable intent. This example stays focused on instructions and agents.
The [skill rendering fixture](../../internal/adapter/testdata/skills/README.md)
can also be inspected with plan, apply and verify in a temporary copy.

Build OpenLune with `go build -o /tmp/openlune ./cmd/openlune`, then copy this
fixture into a temporary repository and run from that copy:

```sh
/tmp/openlune plan --client copilot-cli
/tmp/openlune apply --yes
/tmp/openlune verify
/tmp/openlune plan
```

The last plan reports no configuration changes. Apply `--client claude-code` in
the same copy to keep both clients' generated outputs. Each command still targets
one client, and selecting another client does not remove existing outputs. To use
only instructions, pass
`--manifest openlune/instructions-only.yaml` on each invocation.

Rendering follows client documentation, but **client runtime behavior has not
been verified**. These commands generate and check files without running a client,
downloading packages or making model calls. They do not prove that a client will
discover the files, enforce a sandbox or make the requested tools available.

Plans show the environment tree, agent descriptions, tool access and configured
model and effort settings. Use `plan --details` for inherited settings, generated diffs,
native tool mappings and full compatibility disclosures. Apply and verify also
accept `--details`; `--plain` changes styling only.
Claude renders declared model identifiers and effort levels. The detailed review explains
where the runtime may override them or fall back to another value. Copilot combines
filename and content search, so its `search` tool requires both `files.find` and
`files.search`.

`openlune/client-settings.yaml` demonstrates how the loader handles omitted and
empty capabilities and client-specific settings. Explicit
empty capabilities without native additions request no tools for Copilot. Claude
rejects a final empty tool list because zero-tool subagents can fail to launch;
an empty capability list can be combined with explicit native additions. Both
clients support their documented model and effort settings; effective runtime
settings remain unqualified.

Apply always computes a fresh plan. Noninteractive apply requires `--yes`;
interactive apply asks for confirmation. `verify` never writes selection or
configuration. Saved executable plans and automatic recovery are deferred.

OpenLune refuses existing unowned outputs even when their bytes match. Local edits
to owned outputs also block apply. Removing a declaration keeps its output and
ownership. Commit the manifest and source inputs rather than generated configuration.
Deleting `.openlune/` does not let OpenLune adopt its outputs automatically.

Run one apply at a time per checkout; OpenLune does not coordinate concurrent
applies. It writes files one at a time, with ownership last. Returned publication failures attempt to restore completed configuration writes.
Failed cleanup or abrupt interruption can leave partial configuration. Before retrying,
inspect outputs, preserve user edits and ownership state, then restore previously
owned files or move new unowned outputs. The
[architecture contract](../../ARCHITECTURE.md#plan-apply-verify-and-ownership--current)
explains these limits.


`openlune/file-changes.yaml` demonstrates the `files.write` family. Run
`plan --manifest openlune/file-changes.yaml --client copilot-cli --details`,
then `apply --yes` and `verify`. The same manifest works with `claude-code`.
It selects read/search tools plus Copilot's `edit` group or Claude's `Edit`,
`Write` and `NotebookEdit`. Editing can reveal existing content. Claude may
require prior reads of existing files, so the example explicitly includes
`files.read`. Native approvals and path rules still apply. This does not grant
shell execution or qualify actual client runtime behavior.


`openlune/native-tools.yaml` demonstrates native-only access. Run
`plan --manifest openlune/native-tools.yaml --client claude-code --details`,
then `apply --yes` and `verify`; Copilot works with the same manifest.
The selected client's `nativeTools` list supplements an explicit capability
list. An empty capability list selects only the native requests. Omitted or
empty additions leave the capability selection unchanged. Nonempty additions
require explicit capabilities rather than inherited defaults.
Names are preserved, with duplicates removed from the final native list.
Detailed review distinguishes portable grants, native requests and the final
allowlist. These are configuration requests, not a guarantee of availability:
Copilot ignores unknown names and Claude may filter tools by execution context.
MCP namespaces and all-tool wildcards are not accepted as native additions.
