# Increment 4c initialization qualification

The later [increment 7a check](managed/README.md) adds real managed TypeScript
initialization. The historical results below cover the external Git case.

Checked on 2026-11-12 using a development build of increment 4c on macOS arm64
(`Darwin/arm64`) and Git 2.49.0. The tested binary SHA-256 was
`8ba1916709de23f1c8407b39e480bf095dc2fc7aeab05495b9ae5c8c531c3af1`.
The replay script writes commands, exit statuses and outcomes to its output file.

The [replay script](run.py) builds no fixtures or substitute initializer. It runs
the installed `/usr/bin/git` with these literal arguments from a temporary
repository root:

```text
git init --bare --initial-branch=main index.git
```

Each OpenLune process receives only `HOME=<empty temporary home>`,
`PATH=/usr/bin:/bin:/usr/sbin:/sbin` and `GIT_CONFIG_NOSYSTEM=1`.
The initializer inherits that environment. There are no tool installations,
downloads, AI clients, model calls or network operations in this check. `/bin/cat`
is a placeholder saved server command; the smoke check does not launch it or
claim MCP protocol compatibility.

The Copilot and Claude manifests use server ID `repository` with distinct native
names, `copilot-repository` and `claude-repository`. Their initialization settings
are identical. All sources, state and generated files stay in temporary
directories, which the script removes after the run.

## Observed results

1. `plan --client copilot-cli --plain` exited 0 and created no Git repository.
2. `apply --client copilot-cli --yes --plain` exited 0. Git created `index.git`,
   whose `HEAD` selected `main`. The attempt was saved as `succeeded`, then MCP
   launch state, native configuration and ownership were published. The CLI
   reported one initialized server.
3. The same apply exited 0 and reported one reused initialization. Every file's
   SHA-256, modification time and mode remained unchanged. Verify exited 0 and
   also changed no files.
4. `apply --client claude-code --manifest openlune/claude.yaml --yes --plain`
   exited 0 and reported one reused initialization. The attempt's bytes, mode and
   modification time stayed unchanged while the second client's configuration
   was published. Claude verify exited 0.
5. In a separate fresh repository, the initializer invoked a deliberately invalid
   Git subcommand. Git and apply exited 1. The attempt was saved as `failed`.
   No `.mcp.json`, `.openlune/mcp.json`, ownership or shared lock was published.
6. Another ordinary `apply --yes` exited 1, required explicit retry and changed no
   files. After correcting the Git arguments, apply with
   `--retry-initialize repository --yes` exited 0, created the bare repository,
   saved success and published configuration. Verify exited 0.

These observations pass increment 4's initialization completion gate. They
qualify this external Git initializer and environment. They do not qualify a real
managed package initializer, every host or runtime, AI-client discovery, MCP
protocol handling, agent permissions or model behavior. Managed initializer
lookup, changed-input rerun, interruption, cancellation, shared-input disagreement,
multiple servers and publication guards have separate offline fixture coverage.

The captured commands use the original flag names. Current builds use
`--retry-init` and `--rerun-init`; the replay script uses these shorter names.

## Repeat the check

Run from the OpenLune source root with Go, Python 3 and Git installed:

```sh
GOCACHE=/tmp/openlune-go-cache go build -buildvcs=false -o /tmp/openlune-4c ./cmd/openlune
python3 internal/initialization/testdata/qualification/run.py /tmp/openlune-4c
```

The script asserts the outcomes above and prints JSON evidence. A failed
assertion or subprocess timeout fails the check. It needs no contributor Git
configuration and never changes the source checkout or the contributor's home.
