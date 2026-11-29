---
title: Committing generated files
description: Choose whether the files OpenLune generates are committed, and what changes when they are.
---

OpenLune turns the manifest into each client's own files, such as `CLAUDE.md`,
`AGENTS.md` or `.mcp.json`. A repository either keeps those files local or
commits them for a list of clients. The maintainer makes that choice in the
manifest.

OpenLune is required to manage the environment, not necessarily to use it.

## The two choices

| | Keep them local | Commit them |
| --- | --- | --- |
| Manifest | no `commit` key | `commit: [claude-code, copilot]` |
| Generated files | ignored by Git | committed for the listed clients |
| Who needs OpenLune | every contributor | whoever changes the manifest |
| Local MCP servers | started through OpenLune, with managed tools and stored credentials | started by the client itself; contributors bring the command and set the variables |

Keeping files local is the default and needs nothing in the manifest.

## Commit files for a list of clients

List the clients under `commit`:

```yaml
version: "0.1"
commit: [claude-code, codex]
instructions:
  project:
    source: instructions.md
```

Then run `openlune apply`, review the plan, and commit the generated files
together with the manifest. One run covers every listed client and does not ask
for a client.

Contributors who use a listed client clone the repository and start working.
Their client finds its files in the checkout.

A contributor who prefers a client you did not list sets it up for their own
checkout:

```sh
openlune apply --client cursor
```

Files that only this client uses stay local to that checkout.

## Keep committed files up to date

Do not edit a generated file. Change the manifest or its sources, run
`openlune apply` and commit the result.

Run `openlune check` in CI. In a repository that commits generated files it
fails when a committed file differs from what the manifest renders, and names
the file.

Line endings do not count as a difference. Git can check the same commit out
with CRLF or LF, so instructions and agent prompts are generated with LF, and
a generated file that differs only in its line endings is up to date.

Skill files are the exception: they are copied byte for byte and compared the
same way. If you set line endings in `.gitattributes`, use the same rule for a
skill's source and its generated copies. Otherwise `check` reports the copies
as different.

## Local MCP servers without OpenLune

A committed entry has to work on every machine, so the client starts the
declared command itself. Three declarations have no effect then, and `check`
names each server that uses one:

- `install.tools`: nothing is installed. Contributors need the command on
  their `PATH`.
- `initialize`: no initializer runs.
- `secret:` sources in `envFrom`: the credential store is not read.

Each `envFrom` target is read from a variable of the environment the client is
launched from: its first `env:` source, or the variable named like the target.
This declaration

```yaml
mcp:
  tracker:
    transport: stdio
    command: tracker-mcp
    envFrom:
      TRACKER_TOKEN: secret:tracker-token
```

makes every client read `TRACKER_TOKEN` from its environment. Clients differ in
what they can express:

| Client | A target that reads a variable |
| --- | --- |
| Claude Code, Copilot | written as `${NAME}` |
| Cursor | written as `${env:NAME}` |
| Codex, Antigravity | passed on only under the target's own name; a target that reads a differently named variable is omitted |

An omitted variable is a deviation that plan shows and apply asks you to
accept.

If the variable is not set, Claude Code and Copilot pass the reference itself
to the server, such as the text `${TRACKER_TOKEN}`. Codex and Antigravity pass
nothing.

Text such as `${HOME}` in `command`, `args` or `env` cannot stay literal in a
client that expands it, so that client rejects the server. `check` fails as
long as any client rejects the manifest, whether you list that client or not.

`openlune verify` tells a contributor what is missing on their machine: a
command that is not found, or a variable that is not set.

## Files that stay local

`.openlune/` holds the checkout's own records and is never committed. Ignore it
in every repository that uses OpenLune.

If the repository commits nothing, also ignore the files of the clients your
contributors use:

| Client | Generated files |
| --- | --- |
| Claude Code | `CLAUDE.md`, `.claude/rules/`, `.claude/agents/`, `.claude/skills/`, `.mcp.json` |
| Copilot | `.github/copilot-instructions.md`, `.github/instructions/`, `.github/agents/`, `.github/skills/`, `.github/mcp.json`, `.mcp.json` |
| Codex | `AGENTS.md`, `.codex/agents/`, `.codex/config.toml`, `.agents/skills/` |
| Cursor | `AGENTS.md`, `.cursor/rules/`, `.cursor/agents/`, `.cursor/skills/`, `.cursor/mcp.json` |
| Antigravity | `AGENTS.md`, `.agents/agents/`, `.agents/skills/`, `.agents/mcp_config.json` |

OpenLune writes only the files and entries the manifest declares. If you keep
files of your own in these locations, ignore the generated ones by name.

In a repository that commits generated files, a contributor's own client
belongs in that contributor's `.git/info/exclude`, not in the shared
`.gitignore`.

## Switching

To start committing, add `commit`, run `openlune apply`, remove the ignore
entries of the listed clients and commit the files.

To stop, remove `commit`, run `openlune apply`, add the ignore entries and
remove the files from Git with `git rm --cached`.

## Current limits

- A local MCP server that runs a file from the repository starts only when
  the client is launched in the repository root. Claude Code, Copilot CLI,
  Codex CLI and Antigravity CLI start the server in the directory they were
  launched in, and a committed entry cannot name the root. In the Antigravity
  App such a server does not start. Cursor has not been observed.
- A file that OpenLune generated earlier and the manifest no longer declares
  is removed only in a checkout that applied it before.
