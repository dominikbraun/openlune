---
title: Overview
description: Declare your project's instructions, agents, skills, and MCP servers once, and set them up in any supported AI client.
---

Every AI coding client has its own idea of where configuration belongs. Claude Code looks for `CLAUDE.md` and `.claude/agents/`. Copilot expects `.github/copilot-instructions.md` and `.agent.md` files. Codex uses TOML in `.codex/`. Grok Build has `.mdc` rules. Antigravity reads `.agents/`.

On a team where people use different tools, you end up either duplicating the same setup five times or telling new contributors to run a page of copy-pasted setup commands.

OpenLune fixes that by treating your AI development environment as code. You declare everything once in `openlune/manifest.yaml`, and each contributor applies it to the client they actually use.

## What you can declare

A single OpenLune manifest covers four parts of a project's AI setup:

- **[Instructions](/docs/guides/instructions/)** — Project-wide coding guidelines and path-scoped rules that apply only to specific files or directories.
- **[Agents](/docs/guides/agents/)** — Custom agents with portable tool capabilities, optional per-client models and reasoning effort, and access to skills or MCP servers.
- **[Skills](/docs/guides/skills/)** — Reusable `SKILL.md` directories and supporting files following the Agent Skills format.
- **[MCP servers](/docs/guides/mcp/)** — Both local `stdio` servers (optionally installed with pinned runtimes and initialized once) and remote `http` servers.

## Supported clients

OpenLune currently supports five AI clients:

| Client | `--client` ID |
| --- | --- |
| GitHub Copilot | `copilot` |
| Claude Code | `claude-code` |
| OpenAI Codex | `codex` |
| Grok Build *(formerly Cursor)* | `grok-build` |
| Antigravity | `antigravity` |

When a client cannot express a declaration verbatim—say, an agent tool restriction in Grok Build or Codex—OpenLune does not silently ignore it or blow up your manifest. It renders the client's closest behavior, names the difference clearly during review, and asks you to accept it before applying. See [Supported clients](/docs/reference/clients/) for the full breakdown.

## How the workflow feels

OpenLune follows a predictable **`plan → apply → verify`** loop, similar to infrastructure-as-code tools:

1. **`openlune plan`** previews every file, tool installation, initializer, and client deviation without touching disk or running commands.
2. **`openlune apply`** shows the plan, waits for your confirmation, installs any declared MCP runtimes in an isolated directory, runs one-time initializers, and writes your client's native configuration files.
3. **`openlune verify`** checks offline that your local setup still matches the manifest, your MCP prerequisites are ready, and required credentials are stored.

If you maintain the manifest for a team, **`openlune check`** validates it against every supported client at once—ideal for CI.

## Design guarantees

A few principles guide everything OpenLune does:

- **Nothing runs behind your back.** `plan` and `verify` are strictly read-only. `apply` always shows what it is about to install, run, or write before you confirm.
- **Your own files stay untouched.** OpenLune tracks the files and config entries it creates. It will never overwrite an existing unmanaged file or a local edit you made by hand.
- **Secrets stay out of Git and config files.** Credentials live in your OS credential store (or environment variables) and are resolved only at the moment an MCP server launches.
- **Optional for contributors.** If you prefer not to require OpenLune on every machine, you can [commit generated files](/docs/guides/to-commit-or-not-commit/) for selected clients and let OpenLune keep them in sync.

## Where to go next

- Ready to try it? Follow [Getting started](/docs/getting-started/) to install OpenLune and set up your first manifest in five minutes.
- Deciding how to roll OpenLune out to a team? Read [To commit or not commit?](/docs/guides/to-commit-or-not-commit/).
- Looking up a specific field or flag? Jump straight to the [Manifest YAML reference](/docs/reference/manifest/) or [CLI reference](/docs/reference/cli/).
