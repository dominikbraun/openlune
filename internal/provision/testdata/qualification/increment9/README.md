# Increment 9: host compatibility

Checked 2026-11-14 on macOS arm64, Go 1.27.3. Linux amd64 managed
provisioning is implemented but **not runtime-qualified**. The available Docker
client could not connect to its daemon; no Linux host, native Windows host or
WSL environment was available. No Linux apply, initializer, installed package
or AI-client MCP launch was executed. Cross-compilation is build evidence only.

## Acquisition and compatibility

The [official release metadata](https://api.github.com/repos/jdx/mise/releases/tags/v2026.11.6)
provides the pinned assets recorded in [release-assets.json](release-assets.json).
The Linux `linux-x64-musl` executable was downloaded independently: 160816408
bytes, SHA-256 `fa7d5e5cad227c0e76f893172eb873964c464785e0fcfbab818cdf058823457d`.
macOS `file` identifies it as x86-64 ELF, static PIE. This avoids a dynamic glibc
requirement for mise itself; it does not qualify downloaded tool binaries or
Linux distributions. No downloaded Linux executable ran on this macOS host.

The macOS asset, storage directory and `darwin/arm64` installation identity are
unchanged. Host identity now follows the actual Go host. Linux installations use
`linux/amd64`, preventing reuse of foreign binaries. Compatible older macOS
records continue through existing reuse readers; there is no format revision or
forced reinstall. The Unix private PATH, HOME/MISE isolation, executable checks,
symlink boundaries and direct `exec.CommandContext` execution are shared by both
implemented hosts. No shell is inserted around commands or arguments.

## Checks and replay

The [macOS smoke result](macos-smoke.json) passed with Copilot CLI 1.0.83,
Python 3.13.9 and mise 2026.11.6: fresh apply, managed initialization, actual
native MCP discovery/initialize/tools/list through a local model stub, verify
and zero-write reuse with mise removed. This preserves a concrete macOS runtime
check; it establishes no Linux client behavior. No paid model call or MCP tool
invocation occurred.

Passed on the macOS host:

- `GOCACHE=/tmp/openlune-increment9-go-cache go test ./...`
- `GOCACHE=/tmp/openlune-increment9-go-cache go vet ./...`
- Linux amd64 test compilation (`GOOS=linux GOARCH=amd64 go test -exec /usr/bin/true ./...`);
  the executor deliberately does not run the foreign test binaries.
- Windows amd64 CLI compilation (`GOOS=windows GOARCH=amd64 go build ./cmd/openlune`).
- `git diff --check`.

Ordinary `go test ./...` uses fake mise and temporary repositories. The managed
workflow checks now run on Linux amd64 as well as macOS arm64, covering apply,
initialization reuse across clients, failed/canceled initialization, retry/rerun,
changed inputs, saved launch without mise, missing executables/roots, acquisition
integrity failures, publication protection and unchanged reuse. These tests do
not qualify a real Linux tool installation or client.

Run the following on a Linux amd64 host with Go 1.27.3 and network access:

```sh
go test ./...
OPENLUNE_MISE_INTEGRATION=1 go test ./internal/mise -run TestManagedReleaseIntegration -v
OPENLUNE_PROVISION_INTEGRATION=1 go test ./internal/provision -run 'TestProvisionIntegration|TestPythonPackageIntegration' -v
OPENLUNE_MCP_INTEGRATION=1 go test ./internal/cli -run TestNativeMCPIntegration -v
```

The provisioning tests use fresh stores, actual Node/Python/npm or Python/uv/PyPI
recipes, direct MCP protocol checks, unchanged reuse with mise removed and missing
installation failures. The optional `OPENLUNE_TEST_MISE_BINARY` variable imports
only the digest-verified executable for the current host, never packages/caches.
The client test requires Copilot installed on the Linux PATH; it uses a fake home
and local model stub, runs a managed initializer during fresh apply, performs
actual MCP initialize/tools/list, verifies and checks unchanged apply without
writes. No paid model call is needed.

Also qualify Claude Code on Linux with the shared inherited-exposure fixture in
[the shared MCP record](../../../../adapter/testdata/mcp-shared/README.md), recording
client version, distribution, kernel, package versions and protocol evidence.
Do not treat the Copilot test as Claude evidence. On WSL, all components must run
inside Linux; the same procedure does not qualify native Windows interoperability.

## Native Windows assessment

Mise itself is not an inherent blocker. The pinned release supplies Windows x64
and arm64 archives, and its [installation documentation](https://github.com/jdx/mise/blob/v2026.11.6/docs/installing-mise.md#windows)
documents native installation. Availability of mise does not establish every
backend or package works on Windows. Qualify concrete npm and Python recipes
rather than rejecting entire backends from missing evidence.

Current OpenLune gaps identified in code:

- Acquisition pins Unix raw executables named `mise`. Windows needs an official
  archive/executable pin and `.exe` publication with the same integrity boundary.
- `externalcommand.Lookup`, saved external launch and managed validation require
  owner-execute bits. Windows needs native executable selection, PATHEXT behavior
  and a deliberate way to handle `.cmd`/`.bat` wrappers without losing literal
  arguments. The current exact-name lookup cannot select ordinary npm wrappers.
- `mise.controlledEnvironment` and `provision.validatePath` use Unix system paths.
  Windows needs explicit system directories, private home equivalents and
  case-insensitive environment-key handling. Environment assembly currently uses
  case-sensitive maps; `Path`/`PATH` must not bypass managed isolation.
- `safeRelative` and saved paths assume Unix path shapes in several boundaries.
  Audit drive letters, UNC paths, both separators and case-insensitive filesystem
  aliases before changing acceptance. Keep manifest-contained sources confined.
- Publication uses chmod, hard links, rename and symlink checks. Verify Windows
  permissions, link privileges, open-file replacement and rollback behavior on a
  real filesystem. Unix shell fixtures need native equivalents.
- Child processes already use Go's direct process APIs, with context cancellation
  and inherited stdio. There is no Unix syscall dependency in production launch
  code. Windows quoting, wrapper execution, cancellation and child cleanup still
  need runtime tests, especially when launched by each native AI client.

This is a focused implementation assessment, not native Windows qualification.
It supports a separate milestone with real host/client access; the remaining
execution and filesystem work is too broad to call complete from a build alone.
