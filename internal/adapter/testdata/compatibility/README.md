# Native compatibility reference fixtures

These are documentation-backed reference examples for Copilot CLI 1.0.107 and
Claude Code 2.1.318, reviewed on 2026-11-08. They are structurally checked offline
and are **not runtime-qualified**. Neither adapter advertises support yet.
Each version directory contains provenance and limitations in `evidence.json`,
a project instruction file, and reviewer/inherited/empty native agent examples.

The candidate reviewer mappings are `read` + `search` for Copilot and
`Read` + `Glob` + `Grep` for Claude. Copilot's search alias combines finding files
and searching text: it must not be assumed to satisfy only one requirement
without granting the other. Full tool footprints, injected tools, inheritance,
model/effort behavior, and zero-tool launch need version-specific runtime checks
before advertising runtime-qualified behavior. These checks do not block broader feature implementation. No shell fallback is implied.

Model and effort are omitted in these native examples to represent inheritance.
They are client-specific in the OpenLune manifest, not shared agent settings.
Native frontmatter can omit `tools` or spell `tools: []`; these cases are kept
separate even where runtime zero-tool behavior remains unresolved.

Tests copy these fixtures and the offline source fixture to temporary
repositories and never launch clients or write into a real home directory.

The configuration implementation (2026-11-09) renders these candidate reviewer
allowlists and omits tools for inheritance, with visible qualification warnings.
Both adapters reject empty capability lists. Claude additionally renders documented
model/effort requests with syntax validation and runtime override/fallback
disclosures; Copilot still rejects explicit model/effort. The current
[Claude subagent reference](https://code.claude.com/docs/en/sub-agents) describes
refusing subagents whose tool lists resolve to nothing; the empty fixture remains
a syntax reference, not a working-launch guarantee. Existing `evidence.json`
statuses have not been promoted. See the [architecture contract](../../../../ARCHITECTURE.md#selection-rendering-and-capability-mapping--current)
for current rendering behavior and the remaining qualification gate.
