# Example project

From the repository root, try instructions, an agent, a skill and managed MCP:

```sh
go build -o bin/openlune ./cmd/openlune
./bin/openlune plan -C example --client copilot
./bin/openlune apply -C example
./bin/openlune verify -C example
./bin/openlune plan -C example
./bin/openlune apply -C example
```

Apply may download mise/Python and run backend code; plan/verify stay offline.
The final plan should show no changes; repeat apply should write nothing.
Keep the binary available for MCP launches. Use `--details` for generated diffs.
Use `claude-code` for Claude; for `codex`, `antigravity` or `cursor`, select
`openlune/all-clients.yaml`. With the default manifest, `codex` and `cursor`
report the reviewer's tool restriction as a deviation to accept. For a separate
project, copy a fresh `example/` and use that path with `-C`.

## Alternative manifests

Add `--manifest openlune/<file>` to every plan, apply, verify and check; only
the client is remembered.
These are complete alternatives. Use a fresh copy when switching manifests.

| File | Demonstrates |
| --- | --- |
| `manifest.yaml` | Instructions, reviewer, skill and managed MCP |
| `instructions-and-agents.yaml` | Instructions and reviewer, no downloads |
| `instructions-only.yaml` | Project instructions alone |
| `all-clients.yaml` | Instructions, reviewer and skill for all five clients |
| `skills-only.yaml` | Local skill and supporting files, no downloads |
| `client-settings.yaml` | Client overrides and inherited/empty tool lists |
| `file-changes.yaml` | An agent with file-editing access |
| `native-tools.yaml` | Client-native web tools |
| `committed-files.yaml` | Generated files committed for Claude Code and Codex |

## Committed files

In a fresh copy with its own Git repository, apply `committed-files.yaml`. One
run sets up Claude Code and Codex without asking for a client:

```sh
./bin/openlune apply -C <copy> --manifest openlune/committed-files.yaml
./bin/openlune check -C <copy> --manifest openlune/committed-files.yaml
```

Remove the `.gitignore` entries of both clients and commit the generated files.
A clone of that repository has nothing to apply. Edit `CLAUDE.md` there; check
should fail and name the file. `apply --client cursor` adds Cursor for that
checkout only. This directory ignores the files of all five clients, so its own
generated files stay out of the OpenLune repository.

## Updates and drift

Edit `openlune/instructions.md`; plan, apply and verify the update. Then edit
`.github/copilot-instructions.md` or `CLAUDE.md` for Claude. Verify should
report drift; apply should refuse the edit. Restore it or use a fresh copy.

<a id="local-skills"></a>

## Try a client

Open the project in your client. Check instructions and select `reviewer`
to review `openlune/probe.py` without edits. Invoke `repository-notes`; confirm
its guidance enters the conversation. Ask for the MCP `runtime` tool.
Verify is local only; see [qualification](../QUALIFICATION.md) for client limits.
