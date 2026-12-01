# OpenLune

OpenLune is a FOSS CLI that treats a repository's AI development environment as
code. Maintainers declare instructions, agents, skills and MCP servers once in
`openlune/manifest.yaml`. A repository has one manifest, so every client set up
in a checkout works from the same declarations. Contributors choose an AI
client (`copilot`, `claude-code`, `codex`, `antigravity` or `grok-build`), review
the setup and apply it.

This document records intent and the desired experience. Code and tests own
behavior and formats; that something is implemented a certain way does not make
it a product requirement. [QUALIFICATION.md](QUALIFICATION.md) records what was
observed in real clients.

## The experience

- **Faithful.** Preserve authored content, version requests and explicit tool
  choices, including the difference between omitted and empty. Never silently
  broaden access, substitute intent or select a client.
- **Deviations, not failures.** A valid declaration the selected client cannot
  express is rendered as the client's closest behavior. Plan names it and what
  the client does instead; apply sets it up only once the contributor accepts
  it, which `--yes` alone does not do. Acceptance is remembered until the
  deviation changes. Invalid input still fails.
- **Predictable `plan → apply → verify`.** Plan previews and executes nothing.
  Apply prepares, initializes and publishes what was reviewed, and asks again
  only when approved work changes materially. Verify checks local configuration
  and prerequisites offline; it never prompts, writes or claims that a client
  discovered anything.
- **`check` for maintainers.** It shows what every client makes of a manifest,
  independent of the checkout and host. Where the repository commits generated
  files, it fails when they differ from the manifest.
- **Reuse.** An unchanged apply writes nothing. Launch-only edits and rotated
  credentials do not reinstall tools, switching clients does not repeat a
  successful initialization, and reuse never upgrades packages.
- **Quiet review.** Show what apply would change: commands, declared overrides,
  deviations, removals and actionable failures. Unchanged resources take one
  line and internals stay behind `--details`. Explain in documentation, not in
  every review, what holds for every declaration.
- **Contributor files are safe.** Never overwrite unmanaged files or local
  edits, and preserve unrelated settings in shared configuration. Removing a
  declaration removes its outputs as a reviewed change, only while they still
  match what OpenLune published and no other client uses them.
- **Local files stay out of Git.** OpenLune's records and the generated files
  a repository does not commit are ignored through rules that stay in the
  clone. Nobody maintains `.gitignore` entries for them.
- **Secrets stay out.** Credential values come from the OS credential store or
  the environment at the moment they are needed. They never enter generated
  configuration, saved state, review output or process arguments.
- **Usable without OpenLune, if the maintainer chooses.** A manifest can list
  clients under `commit` whose generated files the repository commits.
  Contributors using one of them need no OpenLune: MCP entries are plain
  commands, and contributors bring the runtime and set the variables. The
  manifest then decides those files, so apply replaces a differing one after
  review, and CRLF and LF line endings count as the same.

## Boundaries

- mise owns tool syntax, backends, versions and dependencies. Pass requirements
  through unchanged; add no allowlist, lock or resolver graph. Managed tools
  are isolated from the contributor's own mise settings, HOME and PATH.
- The AI client owns discovery, tool availability, permissions, authentication,
  connections and server lifecycle. OpenLune is neither a sandbox nor a
  supervisor, and selecting tools is not a security boundary.
- Source content is literal. Do not evaluate templates, URLs, globs or shell
  substitutions in it; clients interpret their own native syntax.
- Rendering executes nothing and writes no files. `mcp run` only launches from
  saved state: it never reads the manifest, installs, initializes or downloads,
  and its stdout belongs to the protocol.
- Package and initializer effects are outside rollback. An initializer runs
  again only on explicit request (`--rerun-init`, `--retry-init`).
- Client configuration launches OpenLune by absolute path, so the installed
  binary stays at a fixed per-user location.

## Validation policy

- Every rejection must protect declared intent, contributor files or an
  execution boundary, or reflect an actual limit of a dependency. Check the
  native interface before narrowing inputs. Tested examples are not allowlists,
  and missing runtime evidence is a qualification limit, not a ban.
- Unknown or unimplemented manifest fields fail rather than disappear.
- Validate at the operation that needs the information, and compare meaningful
  inputs before invalidating saved state. Do not require complete metadata for
  convenience.
- After a failure, report what was affected and keep ownership and attempt
  records. Never discard them so that a retry succeeds.
- Assume trusted local directories and one apply at a time. Add crash recovery,
  cross-process coordination, supervision or migration frameworks only for a
  concrete use case.
- Local state written before the first release has no compatibility promise.

## Scope

Managed provisioning covers macOS and Linux on arm64 and amd64, and Windows on
amd64. Next: qualify the Windows contributor journey on a native host;
cross-compiled checks do not substitute for it.

Not built: adoption of existing files, a whole-checkout uninstall, cleanup of a
previously selected client's outputs, explicit package upgrades, per-agent MCP
tool selection and moving a checkout without reapplying. These are current
limits, not product rules or commitments.
