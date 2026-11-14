# Provisioning qualification

Last runtime checks: 2026-11-14, Go 1.27.3 and mise 2026.11.6.
These results cover the listed environments and recipes; they are not input
allowlists or guarantees for other client versions and hosts.

| Host | Status |
| --- | --- |
| macOS arm64 | Tests and vet passed. Copilot CLI 1.0.83 passed fresh managed installation, initialization, MCP connection, verify and unchanged reuse. |
| Linux amd64 | Tests, vet, acquisition and managed workflows passed on Debian 12 under Rosetta amd64 emulation in Docker, running as root. Copilot CLI 1.0.112 and Claude Code 2.1.325 connected through saved managed launches. Hardware-native and unprivileged execution were not separately checked. |
| Windows amd64 | Implemented; test cross-compilation and vet passed. No native Windows environment was available. Runtime, package installation, filesystem behavior and both clients remain unqualified. |

Managed checks covered Python 3.13.9 with uv 0.12.10/HTTPie 3.2.4 and
Node 24.22.3 with CodeGraph 1.6.0. macOS checks also covered jq 1.8.1 and
TypeScript 5.9.3 initialization. Saved launches and unchanged reuse worked with
mise unavailable; missing prerequisites failed without reinstalling.

Client probes use disposable homes: Copilot talks to a local model stub, and
Claude uses its public MCP health command. They check initialize/tools/list,
without paid model calls or tool invocation. These checks do not establish
model-visible tool availability or instruction, agent and skill behavior.

## Replay on macOS or Linux

From the repository, with Go and the corresponding AI client on PATH:

```sh
go test ./...
go vet ./...
OPENLUNE_MISE_INTEGRATION=1 go test ./internal/mise -run TestManagedReleaseIntegration -count=1 -v
OPENLUNE_PROVISION_INTEGRATION=1 go test ./internal/provision -run 'Integration$' -count=1 -v
OPENLUNE_MCP_INTEGRATION=1 go test ./internal/cli -run TestNativeMCPIntegration -count=1 -v
```

For the Linux Claude check, build the CLI and run:

```sh
go build -o /tmp/openlune ./cmd/openlune
python3 internal/provision/testdata/qualification/linux/claude-run.py /tmp/openlune /tmp/openlune-claude-results
```

The integration checks download and execute declared packages. Optional
`OPENLUNE_TEST_MISE_BINARY` reuses only a digest-verified executable.
WSL remains unqualified; a Linux run does not establish Windows interoperability.

## Replay on Windows

On native Windows amd64, install Go and Git. Node on PATH enables the batch
argument roundtrip test; Developer Mode or symlink privilege enables link tests.
From PowerShell at the repository root:

```powershell
& .\internal\provision\testdata\qualification\windows\replay.ps1
# Also install real packages and connect through both installed clients:
& .\internal\provision\testdata\qualification\windows\replay.ps1 -Managed -Copilot -Claude
```

The Claude probe also needs Python. The runner writes results and logs to a
temporary directory, or `-EvidenceDirectory`. Inspect failures and skipped tests
before recording qualification. The runner itself has not been executed on Windows.
`-FullSuite` includes historical Unix fixtures that are not yet portable.

## Focused workflow replays

These macOS-tested scripts use temporary projects and download real packages.
Each script documents its arguments:

- [Installation and reuse](7d-run.py): Python, npm and native tools.
- [Managed initialization](7d-initialization-run.py): reuse across clients,
  explicit rerun and failed-attempt retry.
- [Workflow compatibility](increment8/run.py): launch-only changes, acquisition
  retry and reuse across CLI versions. The prior binary used was revision
  `14689920ae11`; an optional simulated upgrade varies acquisition constants.

Keep replay code and a concise outcome here. Generated logs stay local and are
ignored by Git. Acquisition pins and record formats belong in code and tests;
completed implementation history is available in Git.
