# Offline loading example

This directory is a complete repository-shaped fixture. Its default manifest is
`openlune/manifest.yaml`; all referenced Markdown is included beneath that
manifest directory. It declares only project instructions and a reviewer.
`openlune/instructions-only.yaml` provides the instructions-only variant.
`openlune/client-settings.yaml` demonstrates capability replacement, explicit
empty and omitted lists, and client-specific model/effort settings.

The loader can load each variant and resolve specs for either reserved client
without a client installation, network access, subprocesses, or configuration
writes. Tests copy this directory into a temporary repository before loading.
Sources are read as text; Markdown includes and commands are never evaluated.

The example is usable through the internal loader API, which is exercised by
`go test ./internal/manifest`. There is no validation command yet. `plan`,
`apply`, `verify`, and both adapter compilers still return unsupported errors.
Client model/effort strings are schema-valid inputs, not a claim of native
support. In particular, an explicit empty tool request still needs client
runtime qualification before it can be applied.
