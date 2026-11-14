# Examples

The default manifest combines project instructions, a reviewer agent and a Python
MCP probe. See [skills/](skills/README.md) for the separate skills example.

## Try it

Run from the OpenLune repository root:

```sh
project_root="$(mktemp -d "${TMPDIR:-/tmp}/openlune-project.XXXXXX")"
go build -o "$project_root/openlune" ./cmd/openlune
cp -R examples "$project_root/project"
cd "$project_root/project"
"$project_root/openlune" plan --client copilot-cli
"$project_root/openlune" apply
"$project_root/openlune" verify
"$project_root/openlune" plan
```

The final plan should report no changes. Use `claude-code` instead for Claude,
`--details` for generated diffs, or `apply --yes` for noninteractive approval.
You can apply the same inherited-exposure MCP declaration to both clients in
one copy. Shared entries remain protected by ownership and declaration agreement.

## Alternative manifests

Select one with `--manifest openlune/<file>` on the first plan. Plan and apply
remember that choice. These are complete alternatives, not overlays; use a fresh
copy to avoid retaining outputs from a previous manifest.

| File | Demonstrates |
| --- | --- |
| `manifest.yaml` | Instructions, reviewer and managed MCP |
| `instructions-and-agents.yaml` | Instructions and reviewer, without downloads |
| `instructions-only.yaml` | Project instructions alone |
| `client-settings.yaml` | Client overrides and inherited versus empty tool lists; Claude rejects the empty lists |
| `file-changes.yaml` | An agent with file-editing access |
| `native-tools.yaml` | Client-native web tools |

## MCP runtime probe

The probe's `runtime` tool reports its Python executable and version. Apply may
download mise and Python and execute backend code; managed installation
is implemented for macOS arm64 and Linux amd64. Linux runtime checks passed on
Debian 12 under Rosetta amd64 emulation (see the [host record](../internal/provision/testdata/qualification/increment9/README.md)).
Mise resolves dependencies during normal installation;
no shared dependency lock is created or required. Unchanged apply reuses the
installation without writes. Plan and verify stay offline. Keep the built OpenLune binary
available for client launches.

These commands configure the project without starting an AI client. They do not
prove client discovery or tool enforcement. See the [main README](../README.md)
for workflow details and [MCP runtime evidence](../internal/cli/testdata/qualification/README.md)
for tested behavior.
