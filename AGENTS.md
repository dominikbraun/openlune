# Apolune implementation instructions

Read PROJECT_BRIEF.md before scaffolding. It is the proposed v0.1 contract; distinguish explicit product decisions from implementation recommendations.

- Build a FOSS, Copilot-first configuration reconciler. Favor reproducibility and native meaning over cross-provider translation.
- Implement M0 then the M1 instructions-only vertical slice. Add agents, skills, MCP configuration and import in the documented order.
- Keep planning pure. Centralize writes behind path checks, ownership, stale-plan validation, locking and recovery journaling.
- Never overwrite unmanaged configuration, ignore local edits, delete removed resources automatically, or infer ownership from matching bytes.
- Never install dependencies, execute setup scripts or launch MCP servers during validation, planning, import or apply. Only an explicit probe may launch the selected server.
- Use current official provider documentation and version-attributed fixtures. Do not invent platform APIs, secret interpolation or unsupported provider capabilities.
- No MCP runtime manager, Terraform-style engine, hosted control plane, or desktop-native scheduled tasks in v0.1.
- Preserve unmanaged JSON entries and native resource semantics. Block unsupported cases with actionable diagnostics.
- Test against temporary repositories and fake home directories. Never modify a contributor's real agent configuration.
- Use the supplied manifest and source tree as an offline example. Do not make the basic example require Node, mise, a package registry or a paid model call.
- Record compatibility and limitations honestly. Unimplemented commands must report that status rather than fake success.

Recommended implementation: a single Go CLI with internal packages and pinned dependencies. See the brief for commands, schema, tests and release gates.
