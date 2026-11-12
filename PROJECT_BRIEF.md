# OpenLune product brief

OpenLune is a FOSS CLI for declaring, reviewing, and reproducing a repository's AI
development setup. Maintainers share instructions, agents, skills, and MCP server
definitions; contributors choose their AI client. OpenLune generates native
configuration and is intended to provision MCP packages, runtimes, and repository
initialization too.

This brief records product direction, scope and priorities.
[ARCHITECTURE.md](ARCHITECTURE.md) explains manifest behavior, technical boundaries
and implementation constraints. [AGENTS.md](AGENTS.md) gives contributor working
instructions. Record each decision in the document responsible for it.

## Product principles

- **Shared intent, native meaning.** Maintain portable configuration once, preserve
  explicit requirements, and allow client-specific enhancements. Reject unsupported
  requests instead of silently weakening them or granting broader tools.
- **Contributor choice.** Select an AI client locally rather than imposing one in
  the shared manifest. Each plan/apply targets one client.
- **Visible variation.** Show how requirements map to client tools, which settings
  are inherited, what will run, and where compatibility is limited. Reproduce
  declared configuration and locked dependencies. Do not promise identical AI
  output or the same permission enforcement across clients.
- **Dependencies included.** Automatic MCP package/runtime installation is a core
  feature. Delegate package management to mise and keep contributor environments isolated.
- **Proportionate safeguards.** Protect unmanaged configuration and local edits.
  Preview changes and publish each file atomically. A partially completed apply may
  need manual repair. General transaction and recovery systems are outside current scope.

## Intended experience

Keep shared inputs in `openlune/manifest.yaml`, with referenced Markdown and skill
directories beside it. Preview with `openlune plan --client <client>`, then run
`openlune apply`. The contributor's choice and ownership state live in local
`.openlune/`; future shared dependency resolution belongs in
`openlune/openlune.lock`.

The manifest declares project instructions, named agents with shared Markdown
prompts and client-specific settings, skills, and MCP servers with optional
installation and initialization. Server tool exposure and agent tool access are
separate. See the [README](README.md#example) for the intended product example and
[offline example](examples/offline/README.md) for the currently runnable subset.

The [manual test project](testdata/manual/README.md) provides a small sandbox for
trying the built CLI and optionally checking actual client discovery. It uses
the current supported manifest subset and is not part of automated tests.

Use OpenLune / `openlune` consistently in naming. The selected self-contained SVG
artwork is in `assets/`: keep the README wordmark's geometry, gradient, and viewBox
synchronized with the master, changing only intrinsic dimensions. Use the same
artwork on light and dark surfaces.

## Current status and next slices

Status as of 2026-11-12. Rendering a client's files does not prove that the client
will discover or execute them as intended.

| Slice | Status / completion gate |
| --- | --- |
| 1. Manifest and fixtures | Implemented: strict instructions/agents subset, source loading, local selection, offline examples and version-attributed native references. |
| 2. Configuration workflow | Implemented: Copilot CLI and Claude Code rendering, plan/apply/verify, ownership and per-file atomic writes. Actual client discovery and effective tools/settings remain runtime-unqualified. |
| 3a. Managed mise acquisition | Implemented internally for mise 2026.11.6 on macOS arm64. CLI commands do not use it yet. Initial npm/CodeGraph checks are recorded in the [qualification evidence](internal/mise/testdata/qualification/README.md). |
| 3b. Locked installation and launch | Implemented internally. Callers declare tools and launch settings; mise manages runtimes and packages. Portable locks and local records cover every discovered installation. Tests on macOS arm64 cover fresh installation and unchanged reuse for Node/Python/CodeGraph together and for native jq. Missing or edited installations fail before launch without downloading. [Qualification evidence](internal/provision/testdata/qualification/README.md). |
| 3c. Native MCP workflow | Next: accept MCP declarations and connect the CLI to installation and launch. Track ownership of JSON entries while preserving unrelated settings. Check conflicts, local edits, actual client launch and unchanged repeat apply. |
| 4. Initialization | Planned: save local success receipts and require explicit retries. Failures prevent new configuration from being published. Successful initialization does not rerun when inputs are unchanged. |
| 5. Broader support | Planned: skills, capabilities, backends and hosts, each with focused tests and honest runtime evidence. |

Increment 3 is complete only when fresh apply → actual client launch → unchanged
repeat apply works end to end. Skills may proceed separately once their small
metadata contract is agreed. Prioritize real client smoke checks. Broader work
does not need to wait for tests of every platform and client combination.

The current loader rejects skills, MCP, provisioning, initialization, automations,
scoped instructions, and native-tool additions. Configuration commands execute no
clients or package code. Keep the intended README workflow distinct from this
implemented subset.

## Open design questions

Settle each contract when its feature is implemented; examples are not schema commitments.

- Provisioning: how multiple servers share a lock, where the CLI stores tools,
  how the manifest declares tool requirements, backend options and more tested
  combinations. Tools that change their installed files need a separate verification
  policy. OpenLune does not guess which runtime caches to ignore.
- Initialization: receipt fields and explicit retry/rerun interface.
- Portability: skill metadata, scoped instructions, agent MCP-tool references,
  native-tool additions, and additional capability families.
- Client lifecycle: switching clients or applying more than one, overlapping
  instruction discovery, and explicitly adopting or importing ownership.
- Later features: HTTP MCP and credentials, automations, additional distribution
  channels, and offline artifact-loading UX.

Saved executable plans, automatic recovery, process supervision, and generic
rollback are deferred. Do not infer automation semantics or other unimplemented
behavior from the product feature list.
