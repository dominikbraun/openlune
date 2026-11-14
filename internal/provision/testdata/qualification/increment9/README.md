# Increment 9: host compatibility

Checked 2026-11-14. Linux amd64 runtime qualification passed in a Debian 12
container using **Rosetta amd64 emulation on an arm64 Docker daemon**, kernel
7.0.14-linuxkit and Go 1.27.3. This is actual Linux executable/client execution,
not hardware-native amd64 evidence or qualification of all distributions. The
[environment and result summary](linux/result.json) bounds the checks below.
macOS arm64's native smoke also passed. No native Windows or WSL environment was
available; those remain unqualified.

## Acquisition and compatibility

The [official release metadata](https://api.github.com/repos/jdx/mise/releases/tags/v2026.11.6)
provides the pinned assets recorded in [release-assets.json](release-assets.json).
The Linux `linux-x64-musl` executable was downloaded independently: 160816408
bytes, SHA-256 `fa7d5e5cad227c0e76f893172eb873964c464785e0fcfbab818cdf058823457d`.
macOS `file` identifies it as x86-64 ELF, static PIE. This avoids a dynamic glibc
requirement for mise itself; it does not qualify downloaded tool binaries or
Linux distributions. The same pinned binary subsequently passed actual Linux
execution and verified reuse in the container.

The macOS asset, storage directory and `darwin/arm64` installation identity are
unchanged. Host identity now follows the actual Go host. Linux installations use
`linux/amd64`, preventing reuse of foreign binaries. Compatible older macOS
records continue through existing reuse readers; there is no format revision or
forced reinstall. The Unix private PATH, HOME/MISE isolation, executable checks,
symlink boundaries and direct `exec.CommandContext` execution are shared by both
implemented hosts. No shell is inserted around commands or arguments.

## Runtime results

| Check | Evidence and outcome |
| --- | --- |
| Linux ordinary suite and vet | [Go suite](linux/go-test.txt), `go vet ./...` exit 0; all packages pass. |
| Linux mise acquisition | [Release check](linux/mise-integration.txt): fresh verified download, actual `2026.11.6 linux-x64` execution, verified reuse without another download. |
| Python application | [Package checks](linux/provision-integration.txt): Python 3.13.9, uv 0.12.10 and HTTPie 3.2.4; saved launch and zero-write reuse with mise removed; missing executable and installation-root failures. |
| npm application | Same package log: CodeGraph 1.6.0, Node 24.22.3, bundled Node 24.16.0 and Python 3.13.9; fresh install, actual MCP initialize/tools/list, saved launch, zero-write reuse without mise, missing-root rejection. |
| Copilot CLI 1.0.112 | [Native test](linux/copilot-integration.txt): fresh apply and managed initializer, native MCP launch/discovery and initialize/tools/list with mise unavailable, explicit exposure reaching one local model-stub request, verify and zero-write unchanged reuse. No paid model request or MCP tool invocation. |
| Claude Code 2.1.325 | [Workflow output](linux/claude-result.json) and [protocol transcript](linux/claude-transcript.jsonl): fresh managed apply/initializer, shared inherited-exposure entry, public `mcp get` reports Connected after mise removal, actual initialize/tools/list, verify and zero-write unchanged reuse. No model request or MCP tool invocation; model-visible tool availability is not established. |
| macOS arm64 | [Smoke result](macos-smoke.json): Copilot CLI 1.0.83, Python 3.13.9 and mise 2026.11.6; fresh apply, managed initialization, native MCP initialize/tools/list through a local model stub, verify and zero-write reuse with mise removed. |

The Linux client processes received separate fake homes and explicitly constructed
environments without credentials. The container received source, not contributor
homes or client configuration. Container processes ran as root; unprivileged
Linux execution was not separately qualified. These MCP checks do not qualify instruction, agent
or skill runtime behavior. Version, recipe, distribution, kernel and emulation
context are part of the evidence, not production input allowlists.

The first Linux suite exposed a fixture assumption: its malicious-HOME test
removed HOME assuming it was empty. A standalone invocation of the Go helper
with no OpenLune production calls created [`.cache/rosetta`](linux/home-cache-probe.txt).
The fixture now preserves HOME by renaming it before replacing it with a symlink;
the intended rejection and no-execution checks remain. The complete suite then
passed, including managed apply, initialization success/failure/cancellation,
retry/rerun, changed inputs, client switching, acquisition integrity errors,
publication protection and saved-launch failures.

Linux qualification used `golang:1.27.3-bookworm` with explicit
`--platform linux/amd64`; the image digest is recorded in `linux/result.json`.
The container installed xz-utils, Git and Python for qualification tooling.
Node 24.22.3 came from the [official Linux distribution](https://nodejs.org/dist/v24.22.3/).
Copilot used its [official npm installation](https://docs.github.com/en/copilot/how-tos/set-up/install-copilot-cli),
`npm install -g @github/copilot`; Claude used its
[official native installer](https://code.claude.com/docs/en/setup),
`curl -fsSL https://claude.ai/install.sh` followed by execution in the container.
Managed recipes used only their declared requirements and fresh private stores.

Earlier macOS checks also passed full tests/vet, Linux amd64 test compilation,
Windows amd64 CLI compilation and `git diff --check`. Cross-compilation alone
establishes no runtime or client support.

## Replay

On a Linux amd64 host with Go 1.27.3 and network access, run from the repository:

```sh
go test ./...
go vet ./...
OPENLUNE_MISE_INTEGRATION=1 go test ./internal/mise -run TestManagedReleaseIntegration -count=1 -v
OPENLUNE_PROVISION_INTEGRATION=1 go test ./internal/provision -run 'TestProvisionIntegration|TestPythonPackageIntegration' -count=1 -v
OPENLUNE_MCP_INTEGRATION=1 go test ./internal/cli -run TestNativeMCPIntegration -count=1 -v
go build -o /tmp/openlune ./cmd/openlune
python3 internal/provision/testdata/qualification/increment9/claude-run.py /tmp/openlune /tmp/openlune-claude-evidence
```

The native client checks require the corresponding client installed on PATH.
Copilot uses a local model stub; Claude uses its public health command. The
[Claude replay script](claude-run.py) extracts the existing smoke server fixture,
applies an inherited-exposure declaration, trusts only its disposable project,
and saves redacted output and protocol evidence. Both checks avoid contributor
credentials and paid providers. No actual MCP tool invocation is requested.

The optional `OPENLUNE_TEST_MISE_BINARY` variable imports only a digest-verified
mise executable for the current host, never installed packages or caches.
On WSL, all components must run inside Linux; the same procedure does not qualify
native Windows interoperability.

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
