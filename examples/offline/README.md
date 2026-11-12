# Offline configuration example

This directory is a complete repository-shaped fixture with project instructions
and a reviewer. Its default manifest is `openlune/manifest.yaml`; every source is
included beneath that directory. `openlune/instructions-only.yaml` provides the
instructions-only variant. Source text is preserved; includes and commands are
never evaluated by OpenLune.

Build OpenLune with `go build -o /tmp/openlune ./cmd/openlune`, then copy this
fixture into a temporary repository and run from that copy:

```sh
/tmp/openlune plan --client copilot-cli
/tmp/openlune apply --yes
/tmp/openlune verify
/tmp/openlune plan
```

The last plan reports no configuration changes. Use another clean copy for
`--client claude-code`. To use only instructions, pass
`--manifest openlune/instructions-only.yaml` on each invocation.

Rendering is documentation-backed and **client runtime behavior remains
unqualified**. These commands generate and verify files without executing a
client, downloading packages, or making model calls. They do not establish client
discovery, sandbox enforcement, or runtime tool availability. Plans disclose tool
mappings and explicit or inherited model/effort. Claude renders declared model
identifiers and effort levels with runtime override/fallback disclosures. Copilot combines filename/content search,
so it requires both `files.find` and `files.search` for its `search` tool.

`openlune/client-settings.yaml` is a loader example, demonstrating omitted versus
empty capabilities and client-specific settings. It is not an apply fixture:
its explicit empty capabilities remain rejected until qualified. Claude's
model/effort fields can be used with the default manifest's supported capabilities.
Explicit model/effort remain unsupported for Copilot CLI.

Apply always computes a fresh plan. Noninteractive apply requires `--yes`;
interactive apply asks for confirmation. `verify` never writes selection or
configuration. Saved executable plans and automatic recovery are deferred.

OpenLune refuses existing unowned outputs even when bytes match; local edits to
owned outputs also block application. Removed resources retain their artifacts
and ownership. Commit manifest/source inputs rather than generated configuration.
Do not delete `.openlune/` and expect its outputs to be adopted automatically.
Run one apply at a time per checkout; concurrent applies are not serialized.
Apply writes files sequentially and ownership last. Failure or interruption can
leave partial configuration, with no automatic rollback. Inspect the outputs;
restore previously owned files or relocate new unowned outputs before retrying.
Preserve user edits and ownership state. See the [architecture contract](../../ARCHITECTURE.md#plan-apply-verify-and-ownership--current)
for these accepted limitations.
