# Local skill source example

This example demonstrates milestone 5a's loader contract. It is not yet a runnable
plan/apply/verify example: both adapters report that skill rendering is
unimplemented. Native rendering and publication belong to milestones 5b and 5c.
The existing [offline example](../offline/README.md) remains runnable.

`openlune/manifest.yaml` declares a stable resource ID and source directory.
`SKILL.md` supplies a separate native name, description and optional descriptive
metadata. The directory name is a source location, not the native output name.
Nested supporting files are copied into the in-memory snapshot unchanged.
Loading does not run commands or interpret body placeholders and references.

Run `go test ./internal/manifest -run TestSkillSourceExample` from the repository
root to load and resolve this example for both clients without writing files,
executing a client or making network requests. The
[architecture](../../ARCHITECTURE.md#repository-skills--source-loading-current-publication-planned)
records the full metadata, symlink and executable-file policy.
