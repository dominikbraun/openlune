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
- [Gemini CLI subagents](https://geminicli.com/docs/core/subagents/) and
  [file tools](https://geminicli.com/docs/tools/file-system/): project Markdown
  profiles, inherited or explicit tools and native model selectors. The
  [strict profile loader](https://github.com/google-gemini/gemini-cli/blob/main/packages/core/src/agents/agentLoader.ts)
  accepts empty tools and slug names but no effort field.
- [Cursor subagents](https://cursor.com/docs/subagents) and
  [project instructions](https://cursor.com/docs/rules#agentsmd): editor profiles
  inherit parent tools; `readonly` is not a tool allowlist. Model selectors can
  include bracket parameters such as effort and context. Rendering preserves
  those parameters and rejects conflicting separately declared effort.

The [architecture](../../../../ARCHITECTURE.md#agents-and-tool-choices) owns
OpenLune's mappings and limits. Client runtime behavior remains unqualified for
instructions and agents; MCP and skills have separate runtime checks.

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
because their profile controls cannot express those choices. Gemini CLI profiles
support tools and model but have no effort field. Native settings and feature
availability remain client-owned.
