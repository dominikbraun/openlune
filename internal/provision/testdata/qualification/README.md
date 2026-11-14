# Provisioning qualification

Last runtime checks: 2026-11-14, Go 1.27.3 and mise 2026.11.6.
These results cover the listed environments and recipes; they are not input
allowlists or guarantees for other client versions and hosts.

| Host | Status |
| --- | --- |
| macOS arm64 | Tests and vet passed. Copilot CLI 1.0.83 and Claude Code 2.1.323 passed fresh managed installation, initialization, MCP connection, verify and unchanged reuse. |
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
OPENLUNE_CLAUDE_MCP_INTEGRATION=1 go test ./internal/cli -run TestClaudeMCPIntegration -count=1 -v
```

The integration checks download and execute declared packages. Optional
`OPENLUNE_TEST_MISE_BINARY` reuses only a digest-verified executable.
WSL remains unqualified; a Linux run does not establish Windows interoperability.

## Replay on Windows

On native Windows amd64, install Go and Git. Node on PATH enables the batch
argument roundtrip test; Developer Mode or symlink privilege enables link tests.
From PowerShell at the repository root:

```powershell
go test ./internal/processcommand ./internal/externalcommand ./internal/processenv -count=1 -v
go test ./internal/cli ./internal/state ./internal/manifest ./internal/initialization ./internal/provision ./internal/mise -run '^TestWindows' -count=1 -v
$env:OPENLUNE_MISE_INTEGRATION = '1'
$env:OPENLUNE_PROVISION_INTEGRATION = '1'
$env:OPENLUNE_MCP_INTEGRATION = '1'
$env:OPENLUNE_CLAUDE_MCP_INTEGRATION = '1'
go test ./internal/mise ./internal/provision ./internal/cli -run 'Integration$' -count=1 -v
```

Both client checks install their own managed Python. Inspect failures and skipped
tests before recording qualification. The full Windows suite still includes
Unix-only fixtures; the commands above target native behavior and integration.

The provisioning integration tests cover real Python, npm and native tools,
including `tsc --init` creating a TypeScript configuration. Ordinary Go tests
cover initializer retry/rerun, reuse across clients and compatible saved state.
Keep only concise runtime outcomes here; acquisition pins and record formats
belong in code and tests.
