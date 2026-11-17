# Agent rendering references

Renderer tests exercise generated instructions and agents, including literal
content, tool selection, inheritance, model and effort. They do not establish
native discovery, effective permissions or model behavior.

The implementation uses these native interfaces:

- [Copilot agent configuration](https://docs.github.com/en/copilot/reference/custom-agents-configuration)
  and [CLI agent guide](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/create-custom-agents-for-cli):
  tool aliases, names and native settings.
- [Copilot CLI reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#custom-agents-reference):
  model and effort precedence. The [field spelling report](https://github.com/github/copilot-cli/issues/4963)
  explains the `reasoning-effort` Markdown spelling used by the renderer.
- [Claude subagents](https://code.claude.com/docs/en/sub-agents) and
  [tools](https://code.claude.com/docs/en/tools-reference): frontmatter, selectors
  and tool behavior. OpenLune preserves explicit empty tool lists; Claude can
  refuse to launch a subagent whose list resolves to no tools. Its frontmatter
  name restrictions apply to file-based agents, not only CLI arguments.
- [Codex project instructions](https://learn.chatgpt.com/docs/agent-configuration/agents-md)
  and [custom agents](https://learn.chatgpt.com/docs/agent-configuration/subagents):
  repository `AGENTS.md` and standalone `.codex/agents/*.toml` profiles, native
  model/effort settings and inherited parent tools. Its feature-disable controls
  cannot express portable file-tool allowlists or native-tool additions.
  The [configuration reference](https://learn.chatgpt.com/docs/config-file/config-reference)
  leaves effort availability with the selected model and client.
- [Antigravity discovery](https://antigravity.google/docs/customization-discovery/),
  [custom subagents](https://antigravity.google/docs/subagents/),
  [agent fields](https://antigravity.google/docs/build-plugins/#subagents) and
  [built-in tools](https://antigravity.google/docs/hooks/#supported-tools): shared
  CLI/App instructions and Markdown profiles under `.agents/agents`. The
  [changelog](https://antigravity.google/docs/changelog/) documents
  `excludeDefaultComponents` for opting out of baseline tools. Version 1.2.7
  retires `list_dir`, `find_by_name` and `grep_search` from defaults while retaining
  them for explicit custom-agent lists. OpenLune disables MCP inheritance for
  explicit tool selections; the client always includes `send_message`.
  Model settings use the Markdown loader's native tiers, rather than the SDK's
  arbitrary model names. Case and surrounding whitespace are validated as the
  native parser does; authored text remains unchanged.
- [Cursor subagents](https://cursor.com/docs/subagents) and
  [project instructions](https://cursor.com/docs/rules#agentsmd): editor profiles
  inherit parent tools; `readonly` is not a tool allowlist. Model selectors can
  include bracket parameters such as effort and context. Rendering preserves
  those parameters and rejects conflicting separately declared effort.

The [architecture](../../../../ARCHITECTURE.md#agents-and-tool-choices) owns
OpenLune's mappings and limits. Runtime checks below qualify only the recorded
surfaces and behavior; MCP and skills have separate runtime checks.

## Client surfaces

The public `copilot` target covers the CLI, Desktop app and native Copilot
harness in VS Code; JetBrains coverage is limited to Copilot CLI sessions.
[Desktop customization](https://docs.github.com/en/copilot/how-tos/github-copilot-app/customize-github-copilot-app)
documents repository/CLI skills and custom agents; the
[common agent reference](https://docs.github.com/en/copilot/reference/custom-agents-configuration)
defines shared agent fields and read/edit/search aliases. The
[JetBrains CLI-session update](https://github.blog/changelog/2026-07-07-codex-as-agent-provider-and-agentic-enhancements-in-jetbrains-ides/)
adds workspace MCP and agent controls. These interfaces do not establish runtime
parity: instructions, agent selection, empty tool lists, model/effort resolution
and skill discovery still require checks on each application version and mode.
The deprecated VS Code Local harness and legacy JetBrains local-agent mode are
outside the current claim.

Codex and Cursor custom agents inherit tools from their parent session. Explicit
portable tools, including an empty selection, and native additions are rejected
because their profile controls cannot express those choices. Antigravity profiles
support tools and model but have no independent effort field. Its CLI and App
require separate runtime qualification; Antigravity IDE and extensions, Gemini
CLI, consumer Gemini and Gemini Code Assist are outside this target.
Native settings and feature
availability remain client-owned.

## Copilot CLI observations

Checked 2026-11-17 on macOS 26.7.3 arm64 with Copilot CLI 1.0.106-8,
Claude Sonnet 5.5 and disposable noninteractive custom-agent profiles. The
`execute` alias ran a harmless shell command through `bash`; `web_fetch` fetched
example.com; the `agent` alias invoked a custom child through `task` and returned
its result. Callable-tool reports included shell result-reading and agent
read/list/write helpers, but those reports alone do not qualify every helper.
`write_bash` was unavailable even when explicitly selected in this mode.
Interactive shell input, PowerShell, web search and other client surfaces were
not qualified. These observations support retaining the documented aliases
without redundant helper additions; they do not establish cross-platform parity.

## Antigravity observations

Checked 2026-11-17 on macOS 26.7.3 arm64 with Antigravity CLI 1.5.10 and App
2.32.2. Workspace instructions and a local skill returned their independent
fixture markers. A custom Markdown agent returned its authored body marker in
both surfaces. In the CLI, a selected `view_file` tool made a successful native
`read_file` call using an exact workspace-path permission. An explicit empty
profile could not read the same file under the same permission. A separate
write-only profile made a successful `write_file` call and created the expected
disposable file.

In the local runs on these versions, the declared `list_dir`, `find_by_name` and
`grep_search` tools were not exposed to the custom agent in either surface.
Removing `excludeDefaultComponents` in a separate CLI probe did not restore them.
SDK-style search selector names failed with native unknown-component errors.
These version-specific observations do not
override the documented custom-agent contract: OpenLune emits its explicit
find/search tools. These checks qualify the observed calls and limitation, not
every native tool, permission mode, parent override or later client version.

Additional CLI checks on the same host with version 1.5.10 and Gemini 3.8 Flash
(High) exercised the web, shell and delegation selectors in a disposable
workspace. `run_command` completed a harmless shell command; `invoke_subagent`
started a custom child in an inherited workspace, `manage_subagents` listed it,
and the child returned its authored marker. `search_web` was called but failed
with `no summary returned from GenerateContent`. The runtime warned that
`read_url_content` was deprecated and had no effect; it was not exposed to the
agent. `manage_task` was available despite its omission from the explicit tool
list. These CLI observations do not change the documented configuration mappings
or qualify App behavior, branch/share workspaces or every lifecycle operation.

## Cursor desktop observations

Checked 2026-11-17 with Cursor 3.30.14 in its desktop editor on macOS 26.7.3
arm64. A freshly applied workspace returned its independent instruction marker
without tool calls. The custom agent appeared in native discovery and a real
child conversation returned its authored body marker. Inherited tools, explicit
model/effort resolution, other versions, CLI and cloud execution were not
qualified by these checks.
