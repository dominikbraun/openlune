# OpenLune product brief

OpenLune is a FOSS CLI for declaring, reviewing, and reproducing a repository's AI
development setup. Maintainers share instructions, agents, skills, and MCP server
definitions; contributors choose their AI client. OpenLune generates native
configuration and is intended to provision MCP packages, runtimes, and repository
initialization too.

This brief owns product direction, scope, and priorities.
[ARCHITECTURE.md](ARCHITECTURE.md) owns manifest semantics, technical boundaries,
and implementation constraints. [AGENTS.md](AGENTS.md) owns contributor working
instructions. Record changes in the document that owns the decision.

## Product principles

- **Shared intent, native meaning.** Maintain portable configuration once, preserve
  explicit requirements, and allow client-specific enhancements. Reject unsupported
  requests instead of silently weakening them or granting broader tools.
- **Contributor choice.** Select an AI client locally rather than imposing one in
  the shared manifest. Each plan/apply targets one client.
- **Visible variation.** Show native mappings, inherited settings, compatibility
  limits, and planned execution. Reproduce declared configuration and locked
  dependencies; do not promise identical AI output or universal permission enforcement.
- **Dependencies included.** Automatic MCP package/runtime installation is a core
  feature. Delegate package management to mise and keep contributor environments isolated.
- **Proportionate safeguards.** Protect unmanaged configuration and local edits,
  preview changes, and write individual files atomically. Partial application may
  require manual repair; broad transaction/recovery machinery is outside current scope.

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

Use OpenLune / `openlune` consistently in naming. The selected self-contained SVG
artwork is in `assets/`: keep the README wordmark's geometry, gradient, and viewBox
synchronized with the master, changing only intrinsic dimensions. Use the same
artwork on light and dark surfaces.

## Current status and next slices

Status as of 2026-11-12. Rendering support does not imply runtime qualification.

| Slice | Status / completion gate |
| --- | --- |
| 1. Manifest and fixtures | Implemented: strict instructions/agents subset, source loading, local selection, offline examples and version-attributed native references. |
| 2. Configuration workflow | Implemented: Copilot CLI and Claude Code rendering, plan/apply/verify, ownership and per-file atomic writes. Actual client discovery and effective tools/settings remain runtime-unqualified. |
| 3a. Managed mise acquisition | Implemented internally for mise 2026.11.6 on macOS arm64; not connected to CLI commands. Bounded npm/CodeGraph checks are recorded in the [qualification evidence](internal/mise/testdata/qualification/README.md). |
| 3b. Locked installation and launch | Next: one qualified backend/platform, minimal lock and launch records, explicit runtimes, fresh install and unchanged reuse. Missing installations must fail at launch without downloading. |
| 3c. Native MCP workflow | Planned: MCP manifest subset, owned JSON entries, actual client launch, preserved unrelated settings, collision/edit checks, unchanged repeat apply. |
| 4. Initialization | Planned: local success receipts and explicit retries; failures prevent new configuration publication, unchanged success never reruns. |
| 5. Broader support | Planned: skills, capabilities, backends and hosts, each with focused tests and honest runtime evidence. |

Increment 3 is complete only after fresh apply → actual client launch → unchanged
repeat apply works end to end. Skills may proceed independently once their small
metadata contract is agreed. Real client smoke checks are an evidence priority;
an exhaustive platform/client matrix is not a prerequisite for broader work.

The current loader rejects skills, MCP, provisioning, initialization, automations,
scoped instructions, and native-tool additions. Configuration commands execute no
clients or package code. Keep the intended README workflow distinct from this
implemented subset.

## Open design questions

Settle each contract when its feature is implemented; examples are not schema commitments.

- Provisioning: lock serialization, prerequisite inference, backend options,
  installation reuse, persisted launch records, and verification depth.
- Initialization: receipt fields and explicit retry/rerun interface.
- Portability: skill metadata, scoped instructions, agent MCP-tool references,
  native-tool additions, and additional capability families.
- Client lifecycle: switching or simultaneously applying clients, instruction
  discovery overlap, and explicit ownership adoption/import.
- Later features: HTTP MCP and credentials, automations, additional distribution
  channels, and offline artifact-loading UX.

Saved executable plans, automatic recovery, process supervision, and generic
rollback are deferred. Do not infer automation semantics or other unimplemented
behavior from the product feature list.
