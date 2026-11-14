# Examples

The default manifest combines project instructions, a reviewer agent and a Python
MCP probe. See [skills/](skills/README.md) for the separate skills example.

## Try it

Run from the OpenLune repository root. This copies the example outside the checkout
and selects instructions and agents without package downloads:

```sh
project_root="$(mktemp -d "${TMPDIR:-/tmp}/openlune-project.XXXXXX")"
go build -o "$project_root/openlune" ./cmd/openlune
mkdir "$project_root/project"
cp -R examples/openlune "$project_root/project/"
cd "$project_root/project"
"$project_root/openlune" plan --client copilot-cli --manifest openlune/instructions-and-agents.yaml
"$project_root/openlune" apply
"$project_root/openlune" verify
"$project_root/openlune" plan
"$project_root/openlune" apply
```

The final plan should report no changes, and repeat apply should write nothing.
Use `claude-code` instead for Claude, `--details` for generated diffs, or
`apply --yes` for noninteractive approval.
To run from another directory, add `-C "$project_root/project"` to each command.

## Try updates and drift detection

Edit `openlune/instructions.md` in the temporary copy, then run plan, apply and
verify again. Plan should show an update; add `--details` to inspect the diff.

Next, edit the generated instruction file: `.github/copilot-instructions.md` for
Copilot or `CLAUDE.md` for Claude. Verify should report drift, and apply should
refuse to overwrite the local edit. Undo that edit exactly or prepare a fresh
copy. Deleting only `.openlune/` leaves unowned outputs that OpenLune cannot adopt.

## Try an AI client

After applying, start your installed client from the temporary project using its
normal interactive workflow. Check that it discovers the project guidance and
the `reviewer` agent. Select that agent and ask it to review `openlune/probe.py`
without changing files. The client uses your authentication and settings.

These are manual discovery checks; OpenLune's verify command checks local
configuration and prerequisites without running the client. Discovery alone does
not prove effective tool permissions. See [agent qualification](../internal/adapter/testdata/compatibility/README.md)
for runtime checks and observed limits.

## Alternative manifests

Choose one with `--manifest openlune/<file>` on the first plan in the walkthrough.
Plan and apply remember that choice. These are complete alternatives, not
overlays; use a fresh copy to avoid retaining outputs from a previous manifest.

| File | Demonstrates |
| --- | --- |
| `manifest.yaml` | Instructions, reviewer and managed MCP |
| `instructions-and-agents.yaml` | Instructions and reviewer, without downloads |
| `instructions-only.yaml` | Project instructions alone |
| `client-settings.yaml` | Client overrides and inherited versus empty tool lists |
| `file-changes.yaml` | An agent with file-editing access |
| `native-tools.yaml` | Client-native web tools |

## MCP runtime probe

Use `--manifest openlune/manifest.yaml` in a fresh copy to include the MCP probe.
You can apply this inherited-exposure MCP declaration to both clients in one copy.
Shared entries remain protected by ownership and declaration agreement.

The probe's `runtime` tool reports its Python executable and version. Apply may
download mise and Python and execute backend code; managed installation
supports macOS arm64 and Linux amd64, with Windows qualification pending
(see [tested environments](../internal/provision/testdata/qualification/README.md)).
Mise resolves dependencies during normal installation;
no shared dependency lock is created or required. Unchanged apply reuses the
installation without writes. Plan and verify stay offline. Keep the built OpenLune binary
available for client launches.

These commands configure the project without starting an AI client. They do not
prove client discovery or tool enforcement. See the [main README](../README.md)
for workflow details and [runtime qualification](../internal/provision/testdata/qualification/README.md)
for tested behavior.
