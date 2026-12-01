---
title: Supported clients
description: Generated file paths, capability-to-tool mappings, and client-specific behavior across Claude Code, Copilot, Grok Build, Codex, and Antigravity.
---

OpenLune supports five AI coding clients. Every client reads the same `openlune/manifest.yaml`, and where a client cannot express a declaration directly, OpenLune renders the closest behavior and surfaces a clear deviation during `plan` and `apply`.

## Feature overview

| Feature | Claude Code (`claude-code`) | Copilot (`copilot`) | Grok Build (`grok-build`) | Codex (`codex`) | Antigravity (`antigravity`) |
| --- | --- | --- | --- | --- | --- |
| Project-wide instructions | Yes | Yes | Yes | Yes | Yes |
| Path-scoped rules | Yes | Yes *(no commas)* | Yes *(no commas)* | Deviation *(skipped)* | Yes *(no commas, ≤ 24 KB)* |
| Custom agents | Yes | Yes | Yes | Yes | Yes |
| Agent tool restrictions | Yes | Yes *(some combined)* | Deviation *(inherits all)* | Deviation *(inherits all)* | Yes |
| Agent `model` | Yes | Yes | Yes | Yes | Yes *(tiers only)* |
| Agent `effort` | Yes *(enum)* | Yes | Yes *(requires `model`)* | Yes | Deviation *(not applied)* |
| Agent `mcp` scoping | Yes *(with explicit capabilities)* | Yes *(with explicit capabilities)* | Deviation *(inherits all)* | Deviation *(inherits all)* | Deviation *(all or nothing)* |
| Skills (`SKILL.md`) | Yes | Yes | Yes *(ID = name)* | Yes | Yes |
| `stdio` MCP servers | Yes | Yes | Yes | Yes | Yes |
| `http` MCP servers | Yes | Yes | Yes | Yes | Yes |
| HTTP `headersFrom` | Yes | Yes | Yes | Partial *(whole value or Bearer)* | Deviation *(omitted)* |
| MCP server `tools` filter | Deviation *(all exposed)* | Yes | Deviation *(all exposed)* | Yes | Yes *(except `[]`)* |

---

## Generated files per client

OpenLune writes only the files and shared-config entries declared in your manifest. Unrelated entries in JSON/TOML config files are preserved.

| Resource | Claude Code | Copilot | Grok Build | Codex | Antigravity |
| --- | --- | --- | --- | --- | --- |
| Repo instructions | `CLAUDE.md` | `.github/copilot-instructions.md` | `AGENTS.md` | `AGENTS.md` | `AGENTS.md` |
| Scoped instructions | `.claude/rules/<id>.md` | `.github/instructions/<id>.instructions.md` | `.cursor/rules/<id>.mdc` | — | `.agents/rules/<id>.md` |
| Agents | `.claude/agents/<id>.md` | `.github/agents/<id>.agent.md` | `.cursor/agents/<id>.md` | `.codex/agents/<id>.toml` | `.agents/agents/<id>.md` |
| Skills | `.claude/skills/<id>/` | `.github/skills/<id>/` | `.cursor/skills/<id>/` | `.agents/skills/<id>/` | `.agents/skills/<id>/` |
| MCP config | `.mcp.json` | `.mcp.json` and `.github/mcp.json` | `.cursor/mcp.json` | `.codex/config.toml` | `.agents/mcp_config.json` |

:::note[Why Copilot writes two MCP files]
Copilot CLI and VS Code read `.mcp.json`, while Copilot CLI sessions in JetBrains IDEs also look for `.github/mcp.json`. Copilot CLI gives root `.mcp.json` precedence for same-named servers, so both files expose a single server without duplicating it.
:::

---

## Capability-to-tool mapping

For clients that support explicit agent tool lists, OpenLune maps the eight portable capabilities as follows:

| Capability | Claude Code | Copilot | Antigravity |
| --- | --- | --- | --- |
| `files.read` | `Read` | `read` | `view_file` |
| `files.find` | `Glob` | `search` *(also grants `files.search`)* | `list_dir`, `find_by_name` |
| `files.search` | `Grep` | `search` *(also grants `files.find`)* | `grep_search` |
| `files.write` | `Edit`, `Write`, `NotebookEdit` | `edit` | `write_to_file`, `replace_file_content`, `multi_replace_file_content` |
| `web.fetch` | `WebFetch` | `web_fetch` | `read_url_content` |
| `web.search` | `WebSearch` | `web` *(also grants `web.fetch`)* | `search_web` |
| `shell.exec` | `Bash`, `PowerShell`, `Monitor`, `Read` | `execute` | `run_command` |
| `agents.delegate` | `Agent` | `agent` | `invoke_subagent`, `manage_subagents` |

**Codex** and **Grok Build** subagents inherit all tools from the parent session, so any declared `capabilities` or `nativeTools` is reported as a deviation there.

---

## Client-specific notes

### Claude Code (`claude-code`)

- **Agent names:** At most 256 characters, no leading hyphen, and no `:`.
- **Effort values:** Validated against `low`, `medium`, `high`, `xhigh`, or `max`.
- **Empty tool lists:** Claude Code may refuse to launch a subagent whose tool list is completely empty (`capabilities: []` with no `nativeTools`, `skills`, or `mcp`); OpenLune prints a disclosure when this happens.
- **Agent MCP names:** Granting a server to a custom agent via `agents.<id>.mcp` generates `mcp__<name>__*`, which requires the server's native name to use only letters, digits, hyphens, and underscores (`^[A-Za-z0-9_-]+$`).
- **Skills:** Avoid resource IDs or skill names `synced` and `anthropic-skills` (or `anthropic-skills:*`), and don't include `.claude-plugin/plugin.json` inside a skill directory. Keep `compatibility` ≤ 500 characters; descriptions longer than 1,536 characters are truncated in Claude's skill listing.
- **MCP server `tools` filter:** Claude Code exposes all tools advertised by a server (any restriction is a deviation). If you commit both `claude-code` and `copilot`, avoid setting a `tools` filter on an `http` server, because Claude Code skips HTTP entries that declare a `tools` list.
- **Checking connections:** Run `/mcp` inside Claude Code to inspect connected servers.

### GitHub Copilot (`copilot`)

- **Agent filenames:** Resource IDs must match `^[a-zA-Z0-9_.-]+$`.
- **Combined tools:** Requesting `files.find` or `files.search` alone grants `search` (deviation); requesting `web.search` alone grants `web` (deviation).
- **Skills:** Copilot keeps its `skill` tool available to every custom agent, so `skills: []` is reported as a deviation. Skill names must start with a letter or digit (≤ 64 characters) and descriptions must be ≤ 1,024 characters.
- **MCP names:** Cannot contain control characters or `}`.
- **Setup tip:** Copilot Desktop requires repository trust and **Current checkout** enabled to pick up workspace MCP servers.

### Grok Build (`grok-build`)

Grok Build (formerly Cursor) continues to read project-local configuration from `.cursor/`.

- **Agents:** Subagents inherit parent tools, skills, and MCP servers—restrictions are reported as deviations.
- **Effort:** Encoded as `model[effort=value]`, so setting `effort` requires an explicit `model` other than `inherit` (and must not conflict with an `[effort=...]` parameter already inside `model`).
- **Skills:** Skill resource IDs must match `^[a-z0-9]+(?:-[a-z0-9]+)*$` (1–64 characters), and `SKILL.md`'s `name` must equal the skill's resource ID.
- **MCP server `tools` filter:** Grok Build exposes all tools advertised by a server.
- **Setup tip:** Grok Build requires enabling project MCP servers in **Tools & MCP** settings the first time you open a project.

### OpenAI Codex (`codex`)

- **Path-scoped rules:** Not supported; entries with `paths` are skipped as a deviation.
- **Agents:** Subagents live in `.codex/agents/<id>.toml` and inherit parent tools, skills, and MCP servers.
- **MCP names:** Must match `^[a-zA-Z0-9_:@/.-]+$`.
- **HTTP `headersFrom`:** Codex does not interpolate arbitrary strings in headers. Whole-value headers (`"${env:NAME}"`) render via `env_http_headers`, and `Authorization: "Bearer ${env:NAME}"` renders via `bearer_token_env_var`. Other templates are omitted as a deviation.
- **Environment passing:** Codex launches MCP servers with a minimal environment and forwards only variables explicitly named in `env_vars` (which OpenLune populates automatically from `env:` sources).

### Antigravity (`antigravity`)

- **Path-scoped rules:** Rendered to `.agents/rules/<id>.md` with `trigger: glob`. Rules whose rendered file exceeds 24,000 bytes are skipped as a deviation so Antigravity doesn't silently truncate them.
- **Models and effort:** `model` must be one of Antigravity's tiers (`inherit`, `flash_lite`, `flash`, `pro`). Custom agents have no `effort` field (setting `effort` is a deviation).
- **Agent skills & MCP:** Custom agents reach skills by reading files, so listing `skills` on an agent with explicit `capabilities` adds `view_file` (reported as a deviation if `files.read` wasn't already requested). `inheritMcp` is all-or-nothing: listing `mcp` servers enables every session server (deviation).
- **HTTP `headersFrom`:** Not supported in workspace MCP config yet; headers under `headersFrom` are omitted as a deviation.
- **MCP `tools: []`:** Antigravity treats an empty `enabledTools` array as all tools, so `tools: []` is reported as a deviation and exposes all tools.
- **Setup tip:** Antigravity App caches same-named MCP servers across checkouts until restarted.
