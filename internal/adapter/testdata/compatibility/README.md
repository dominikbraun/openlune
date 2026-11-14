# Agent rendering references

Renderer tests exercise generated instructions and agents, including literal
content, tool selection, inheritance, model and effort. They do not establish
native discovery, effective permissions or model behavior.

The implementation uses these native interfaces (reviewed 2026-11-12/13):

- [Copilot agent configuration](https://docs.github.com/en/copilot/reference/custom-agents-configuration)
  and [CLI agent guide](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/create-custom-agents-for-cli):
  tool aliases, names and native settings.
- [Copilot CLI reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#custom-agents-reference):
  model and effort precedence. The [field spelling report](https://github.com/github/copilot-cli/issues/4963)
  explains the `reasoning-effort` Markdown spelling used by the renderer.
- [Claude subagents](https://code.claude.com/docs/en/sub-agents) and
  [tools](https://code.claude.com/docs/en/tools-reference): frontmatter, selectors
  and tool behavior, including failure when a tool list resolves to nothing.

The [architecture](../../../../ARCHITECTURE.md#agents-and-tool-choices) owns
OpenLune's mappings and limits. Client runtime behavior remains unqualified for
instructions and agents; MCP and skills have separate runtime checks.
