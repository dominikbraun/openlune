---
title: To commit or not commit?
description: Decide whether to keep generated AI client files local to each checkout or commit them to Git for contributors without OpenLune.
---

Sooner or later, every team adopting OpenLune hits the same question: *should we `.gitignore` the generated `CLAUDE.md`, `.github/agents/`, and `.mcp.json` files—or commit them to Git?*

There is no single right answer here—it is a real **trade-off** between full OpenLune features and zero-friction onboarding:

- **Don't commit (keep files local):** OpenLune configures your local MCP servers to start through the OpenLune MCP launcher (`openlune mcp run`). That gives you isolated tool provisioning, one-time initializers, and secrets management via your OS keyring—and keeps generated files out of Git diffs. The catch: every collaborator on the project needs OpenLune installed.
- **Commit generated files:** OpenLune writes plain, standard client configurations with no OpenLune launcher in the middle. Collaborators don't need OpenLune installed at all—they clone the repo and go. The catch: without the launcher, they bring their own MCP runtimes and export environment variables themselves, without OS keyring integration.

OpenLune is required to manage the environment, not necessarily to use it.

## Which way should you lean?

As a rule of thumb:

- **Keep files local** for **company teams** and **FOSS projects that already maintain a higher bar for contributing**. Everyone has a standard dev setup anyway, so installing one CLI is a small ask in exchange for managed MCP servers and OS-keyring secrets.
- **Commit generated files** for **projects that welcome drive-by contributions** and want to keep onboarding friction as low as possible. Contributors who drop in for a single PR shouldn't have to install another tool just to get your project's instructions, agents, and skills.

## Comparing the two setups

| | Keep files local *(default)* | Commit generated files |
| --- | --- | --- |
| **Manifest** | No `commit` key | `commit: [claude-code, copilot]` |
| **Generated files** | Ignored by Git | Committed for the listed clients |
| **Who needs OpenLune** | Every contributor | Anyone editing the manifest (or using an unlisted client) |
| **Local MCP servers** | Started via the OpenLune MCP launcher (managed tools, initializers, OS keyring secrets) | Plain, standard client config; contributors install commands and set env vars themselves |

## Option 1: Keep generated files local (default)

Don't add a `commit` key to `openlune/manifest.yaml`. Instead, add `.openlune/` and the generated files for the clients your team uses to `.gitignore`:

```text
# OpenLune local state (always ignore)
.openlune/

# Claude Code
CLAUDE.md
.claude/rules/
.claude/agents/
.claude/skills/
.mcp.json

# Copilot
.github/copilot-instructions.md
.github/instructions/
.github/agents/
.github/skills/
.github/mcp.json
.mcp.json

# Codex
AGENTS.md
.codex/agents/
.codex/config.toml
.agents/skills/

# Cursor
AGENTS.md
.cursor/rules/
.cursor/agents/
.cursor/skills/
.cursor/mcp.json

# Antigravity
AGENTS.md
.agents/rules/
.agents/agents/
.agents/skills/
.agents/mcp_config.json
```

:::note[Already have hand-written files in those folders?]
OpenLune writes only the files and config entries declared in your manifest. If you keep personal or manual files inside `.claude/agents/` or `.github/instructions/`, ignore OpenLune's generated files by name instead of ignoring the whole directory.
:::

## Option 2: Commit generated files for chosen clients

List the clients whose files you want checked into Git under `commit`:

```yaml
version: "0.1"
commit: [claude-code, codex]

instructions:
  project:
    source: instructions.md

agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
```

Run `openlune apply`, review the plan, and commit the generated files alongside `openlune/manifest.yaml`. One `openlune apply` run generates files for **every client listed in `commit`** without asking you to pick a client.

From that point on:

- Contributors using a listed client (`claude-code` or `codex`) just clone the repo and start working. No OpenLune needed.
- A contributor who prefers an unlisted client (say, Cursor) can still run:
  ```sh
  openlune apply --client cursor
  ```
  Files unique to Cursor stay local to their checkout. They can ignore those in their personal `.git/info/exclude` instead of changing the shared `.gitignore`.

### Keeping committed files in sync

Treat generated files as build outputs: don't edit `CLAUDE.md` or `.codex/agents/reviewer.toml` by hand. Edit `openlune/manifest.yaml` (or its source files), run `openlune apply`, and commit the result.

Because the manifest is the source of truth for committed clients, `openlune apply` will replace a differing committed file after showing you the change in review.

Add `openlune check` to your CI pipeline. In a repo with `commit`, `openlune check` fails whenever a committed file is missing or differs from what the manifest renders—and tells you exactly which file is stale.

:::tip[Line endings across macOS, Linux, and Windows]
Git can check the same commit out with LF or CRLF depending on a contributor's settings. OpenLune generates instructions and agent prompts with LF and ignores LF/CRLF differences when comparing them.

**Skills are the exception:** skill files are copied and compared byte-for-byte. If you use `.gitattributes` to control line endings, apply the same rule to both your skill source folder and the generated skill directory—otherwise `openlune check` will flag them as different.
:::

## What changes for local MCP servers when committed

A committed MCP entry has to work on any machine without OpenLune, so the client starts your declared `command` directly instead of calling `openlune mcp run`.

Three features depend on OpenLune running locally, so they have **no effect** for committed entries (`openlune check` prints a notice naming any server that uses them):

- `install.tools` — Nothing is installed; contributors need `command` on their `PATH`.
- `initialize` — No initializer runs.
- `secret:` sources in `envFrom` — The OS credential store is not consulted.

Instead, every `envFrom` target reads an environment variable from the environment the client was launched from—specifically, its first `env:` source, or a variable with the same name as the target if only `secret:` sources were listed. For example:

```yaml
mcp:
  tracker:
    transport: stdio
    command: tracker-mcp
    envFrom:
      TRACKER_TOKEN: secret:tracker-token
```

In a committed repo, every client reads `TRACKER_TOKEN` from its environment, formatted in each client's native syntax:

| Client | How the variable is passed |
| --- | --- |
| Claude Code, Copilot | Written as `${NAME}` |
| Cursor | Written as `${env:NAME}` |
| Codex, Antigravity | Forwarded only under the target's own name; reading from a differently named variable is omitted (reported as a deviation) |

Two subtleties to keep in mind:

- **Unset variables:** If `TRACKER_TOKEN` isn't set, Claude Code and Copilot pass the literal text `${TRACKER_TOKEN}` to the server; Codex and Antigravity pass nothing.
- **No `${...}` literals in `command`, `args`, or `env`:** Because Claude Code, Copilot, and Cursor expand variable placeholders in plain entries, literal strings like `${HOME}` (or `$NAME` in Copilot) cannot stay literal and are rejected. Use `envFrom` instead.
- **Checking prerequisites locally:** Contributors who *do* have OpenLune installed can run `openlune verify` to see whether a plain MCP server's command is missing from `PATH` or a referenced variable isn't set.

## Switching later

You aren't locked into your first choice.

**From local to committed:**
1. Add `commit: [...]` to `openlune/manifest.yaml`.
2. Run `openlune apply`.
3. Remove the listed clients' files from `.gitignore` (keep `.openlune/` ignored).
4. Commit the manifest and generated files.

**From committed back to local:**
1. Remove `commit` from `openlune/manifest.yaml`.
2. Run `openlune apply`.
3. Add the generated files back to `.gitignore`.
4. Stop tracking them in Git without deleting your local copies:
   ```sh
   git rm --cached CLAUDE.md .claude/agents/reviewer.md
   ```

## Current limits to know

- **Repo-relative MCP commands:** A plain committed MCP server that runs a script inside the repository (like `./scripts/mcp.py`) only starts when the client is launched from the repository root, because CLI clients launch project servers in their current working directory and Antigravity App starts them in `/`.
- **Removing old files:** A generated file that you later remove from the manifest is automatically deleted only in checkouts that previously applied it with OpenLune.
