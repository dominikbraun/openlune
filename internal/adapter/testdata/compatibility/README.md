# Native compatibility reference fixtures

These examples follow documentation for Copilot CLI 1.0.107 and Claude Code
2.1.318, reviewed on 2026-11-08. Offline tests check their structure, but **client
runtime behavior has not been verified**. Neither adapter claims runtime-tested
instructions or agent support yet. MCP has separate
[3c runtime evidence](../../../cli/testdata/qualification/README.md).

Each version directory contains sources and limits in `evidence.json`, a project
instruction file, and native agent examples for a reviewer, inherited tools and
an empty tool list.

The proposed reviewer mappings are `read` + `search` for Copilot and
`Read` + `Glob` + `Grep` for Claude. Copilot's search alias both finds files and
searches text. Granting it for only one requirement would also grant the other.

Before claiming runtime-tested behavior, check each client version for all
capabilities its tools grant, any tools added by the client, inheritance, model
and effort settings, and launch with zero tools. These checks do not block broader
feature work. There is no fallback to a shell.

Model and effort are omitted in these native examples to represent inheritance.
They are client-specific in the OpenLune manifest, not shared agent settings.
Native frontmatter can omit `tools` or spell `tools: []`; these cases are kept
separate even where runtime zero-tool behavior remains unresolved.

Tests copy these fixtures and the offline source fixture to temporary
repositories and never launch clients or write into a real home directory.

The configuration implementation (2026-11-09) renders these reviewer allowlists.
It omits tools when they should be inherited and shows warnings about untested
runtime behavior. Copilot renders empty capability lists as `tools: []`; Claude
rejects them because zero-tool subagents can fail to launch. Copilot also renders
empty MCP exposure as `tools: []`, with a review disclosure. Neither empty-list
case has runtime qualification. Both adapters render model and effort requests.
Plans explain where the runtime may override them or fall back to another value.
Copilot preserves model identifiers without a catalog and renders effort as the
Markdown field `reasoning-effort`. It accepts `low`, `medium`, `high`, `xhigh` and
`max`, leaving model/account support to the client. Omitted settings inherit.

The [Copilot CLI reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#custom-agents-reference)
documents model/effort precedence and fallback but uses `reasoningEffort`. The
[spelling report](https://github.com/github/copilot-cli/issues/4963) and
[feature discussion](https://github.com/github/copilot-cli/issues/2904) report the
working hyphenated Markdown field. These sources were reviewed on 2026-11-12.
Offline tests cover model-only, effort-only, combined and inherited settings,
literal encoding, validation failures and plan/apply/verify convergence. They do
not qualify effective model selection or effort for a client version/account.

The [Claude subagent reference](https://code.claude.com/docs/en/sub-agents) describes
refusing subagents whose tool lists resolve to nothing. The empty fixture shows
syntax only; it does not guarantee a working launch. Existing `evidence.json`
statuses remain unchanged. The
[architecture contract](../../../../ARCHITECTURE.md#selection-rendering-and-capability-mapping--current)
describes current rendering behavior and the runtime checks still needed.

Native agent names are separate from output filenames, which use OpenLune resource
IDs. Naming checks follow the current [Copilot agent guide](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/create-custom-agents-for-cli),
[Copilot MCP naming reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#mcp-server-naming),
[Claude agent reference](https://code.claude.com/docs/en/sub-agents#frontmatter-reference)
and [Claude MCP CLI naming reference](https://code.claude.com/docs/en/mcp#import-servers-from-claude-desktop),
reviewed on 2026-11-12. Offline tests cover broad names, client-specific rejection,
literal prompt text and discovery disclosures. These checks do not extend the
runtime evidence or the older fixtures' version attribution.
