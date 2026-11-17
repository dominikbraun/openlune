# Example project

This directory is an OpenLune project root. Its default manifest combines project
instructions, a reviewer agent, the `repository-notes` skill and a managed Python
MCP probe. Generated client files and local state are ignored here.

## Try it

From the OpenLune repository root:

```sh
go build -o bin/openlune ./cmd/openlune
./bin/openlune plan -C example --client copilot
./bin/openlune apply -C example
./bin/openlune verify -C example
./bin/openlune plan -C example
./bin/openlune apply -C example
```

Apply may download mise and Python and execute backend code for the MCP probe.
Plan and verify stay offline. To try instructions and agents without downloads,
add `--manifest openlune/instructions-and-agents.yaml` to the first plan instead.
See the alternatives below for other focused setups.

The final plan should report no changes, and repeat apply should write nothing.
Use `claude-code` instead for Claude. For `codex`, `antigravity` or `cursor`, use
`--manifest openlune/all-clients.yaml` to try a compatible agent and skill setup.
Codex and Cursor agents inherit tools; the example uses explicit read/search
choices only for clients that can represent them. Use `--details` for generated diffs, or
`apply --yes` for noninteractive approval. You can also change into `example/`
and run OpenLune there without `-C`.

To experiment in a separate copy, copy this directory from a fresh checkout:

```sh
project_root="$(mktemp -d "${TMPDIR:-/tmp}/openlune-project.XXXXXX")"
cp -R example/. "$project_root/"
./bin/openlune plan -C "$project_root" --client copilot
./bin/openlune apply -C "$project_root"
./bin/openlune verify -C "$project_root"
```

Keep the built OpenLune binary available for client launches. Use a fresh project
copy when switching to a manifest that removes resources: removed declarations
currently retain their generated files and ownership.

## Try updates and drift detection

Edit `openlune/instructions.md` in the example project, then run plan, apply and
verify again. Plan should show an update; add `--details` to inspect the diff.

Next, edit the generated instruction file: `.github/copilot-instructions.md` for
Copilot or `CLAUDE.md` for Claude. Verify should report drift, and apply should
refuse to overwrite the local edit. Undo that edit exactly or prepare a fresh
copy. Deleting only `.openlune/` leaves unowned outputs that OpenLune cannot adopt.

## Try an AI client

After applying, start your installed client from the example project using its
normal interactive workflow. Check that it discovers the project guidance,
the `reviewer` agent and the `repository-notes` skill. Select the reviewer and ask
it to review `openlune/probe.py` without changing files. The client uses your
authentication and settings.

These are manual discovery checks; OpenLune's verify command checks local
configuration and prerequisites without running the client. Discovery alone does
not prove effective tool permissions. See [agent qualification](../internal/adapter/testdata/compatibility/README.md)
for runtime checks and observed limits.

## Alternative manifests

Choose one with `--manifest openlune/<file>` on the first plan. Plan and apply
remember that choice. These are complete alternatives, not overlays; use a fresh
copy to avoid retaining outputs from a previous manifest.

| File | Demonstrates |
| --- | --- |
| `manifest.yaml` | Instructions, reviewer, local skill and managed MCP |
| `instructions-and-agents.yaml` | Instructions and reviewer, without downloads |
| `instructions-only.yaml` | Project instructions alone |
| `all-clients.yaml` | Instructions, reviewer and skill for all five clients, without downloads |
| `skills-only.yaml` | Local skill and supporting files, without downloads |
| `client-settings.yaml` | Client overrides and inherited versus empty tool lists |
| `file-changes.yaml` | An agent with file-editing access |
| `native-tools.yaml` | Client-native web tools |

## Local skills

The `repository-notes` skill includes Markdown guidance and an executable
supporting script. OpenLune publishes each file separately; it does not own the
directory or run the script during plan, apply or verify. The native name and
resource ID happen to match here, but they are independent settings.

Copilot files appear under `.github/skills/repository-notes/`. Repeat apply with
`--client claude-code` to publish `.claude/skills/repository-notes/` as well.
Each client keeps separate owned files. Copilot can also discover the Claude
location; coexistence does not guarantee discovery isolation.

Edit a source file to review an update. Change its owner-execute bit to review a
permission update. New files use 0644 or 0755. Updates preserve other existing
permissions and change only the owner-execute bit. The CLI's `--details` review
shows every source/output mapping, byte diff and requested mode.

Unrelated files in the native directory remain unmanaged. A declared file cannot
overwrite an unmanaged destination, even when its bytes match. Local byte or
owner-execute edits block apply and verify until restored or reviewed manually.
Removing a file or skill declaration retains its generated files and ownership;
those files can remain discoverable or affect execution.

See [skill qualification](../internal/adapter/testdata/skills/qualification/README.md)
for actual client discovery and invocation checks and observed limits.

## MCP runtime probe

The default manifest includes the MCP probe. You can apply this inherited-exposure
MCP declaration to both clients in one project. Shared entries remain protected
by ownership and declaration agreement.

The probe's `runtime` tool reports its Python executable and version. Managed
installation supports macOS arm64 and Linux amd64, with Windows qualification
pending (see [tested environments](../internal/provision/testdata/qualification/README.md)).
Mise resolves dependencies during normal installation; no shared dependency lock
is created or required. Unchanged apply reuses the installation without writes.

These commands configure the project without starting an AI client. They do not
prove client discovery or tool enforcement. See the [main README](../README.md)
for workflow details and [runtime qualification](../internal/provision/testdata/qualification/README.md)
for tested behavior.
