# Contributor workflow simplification checks

Checked on 2026-11-14 on macOS arm64 with Go 1.27.3 and mise 2026.11.6.
The checks use temporary projects and empty homes. They execute declared package
code but use no contributor configuration and make no model requests.

## Replay

Build the current CLI and a prior version-5 launch-record CLI from separate source
directories. The prior binary used here came from revision
`14689920ae11` before these changes. Run:

```sh
GOCACHE=/tmp/openlune-increment8-go-cache go build -o /tmp/openlune-new ./cmd/openlune
python3 internal/provision/testdata/qualification/increment8/run.py \
  /tmp/openlune-new /tmp/openlune-old /tmp/increment8-evidence.json
```

An optional fourth argument supplies a simulated upgrade binary. The recorded
simulation builds the same source with only the mise acquisition pin and
integration revision constants changed to `2099.1.0` and
`simulated-future-integration`. It does not download that fictitious release.
This tests offline compatibility across constant changes, not a released upgrade.

The tested new binary SHA-256 was
`2722eda846880789482a2fc339bb5e4b789b906fcd676f50f28e9f40fcda0224`.
The replay output records binary hashes, commands, exit codes and assertions,
with temporary paths redacted. The script removes its temporary
projects, installations, downloads and homes on completion or failure.

## Real workflow coverage

- An old binary installs jq 1.8.1 and records successful initialization. The new
  binary changes launch arguments and a server override hidden by the initializer.
  It retains installation bytes and paths, upgrades compatible attempt metadata,
  launches the changed arguments and repeats no initializer effects.
- Applying the same manifest for Claude shares the native entry and reuses the
  successful initializer. Removing managed mise, cache, state and `empty.toml`
  still permits direct launch, offline verification and zero-write repeat apply.
- A deliberately unreachable download proxy causes acquisition failure. No
  installation directory remains; repeating ordinary apply succeeds.
- Node 24.22.3 and npm TypeScript 5.9.3 install normally. `tsc --init` runs once.
  Removing its command lookup causes discovery without rewriting the successful
  attempt or `tsconfig.json`. Changing the server from Node to `tsc --version`
  keeps the original installation and launches the newly selected command.
- Python 3.13.9, uv 0.12.10 and HTTPie 3.2.4 install from an empty private
  environment. The saved command reports HTTPie 3.2.4. Normal `mise install` in a
  separate empty environment accepts the same ordered recipe and reports the
  same application version. No preinstalled installer or warm package cache is
  supplied to either recipe.
- A repository-relative executable under a directory containing spaces resolves
  through `-C` and receives a literal argument containing `$` without expansion.
- The simulated integration update reads and launches the prior installation
  with mise unavailable and preserves its record and successful attempt.

Mise continues to own installation and command discovery through its supported
[`install`](https://github.com/jdx/mise/blob/v2026.11.6/docs/cli/install.md),
[`which`](https://mise.jdx.dev/cli/which.html) and
[configuration](https://mise.jdx.dev/configuration.html) interfaces. The pinned
installation contract was checked in [7d](../7d-installation.md); increment 8
changes OpenLune's state and operation boundaries, not mise's resolution rules.

## Offline and client evidence

`go test ./...`, `go vet ./...` and `git diff --check` passed. Go commands
used `GOCACHE=/private/tmp/openlune-increment8-go-cache` to keep build artifacts
inside temporary storage.

The Go suite covers acquisition cancellation, uncertain package effects,
incomplete/invalid installations, containment, selected-command independence,
multiple legacy installations, unsupported records/hosts, preparation-file
restoration and preservation of edits. Application tests cover both client orders,
independent servers sharing tools, launch review, meaningful initializer changes,
legacy attempt migration, refusal, cancellation, explicit retry/rerun and changes
during review or execution. Relative commands include missing and nonexecutable
targets, links, parent paths and unchanged reuse. Default/details output retains
terminal escaping and narrow-terminal coverage.

The [native client evidence](../../../../adapter/testdata/mcp-shared/README.md)
records Copilot CLI 1.0.106-8 discovering the common entry and Claude Code 2.1.323
connecting to a fixture server, initializing MCP and listing tools. These checks
use public client commands and no model. Both adapters preserve explicit exposure
semantics; Claude still rejects unsupported explicit exposure lists.

## Limits

The jq, TypeScript and HTTPie launches are command-level checks, not MCP protocol
qualification for those tools. Native fixture checks do not establish full model
availability, effective tool permissions or every supported client version.
Other hosts and arbitrary recipes remain unqualified. Package contents and
initializer outputs are not audited. Missing actual runtime prerequisites still
fail; disposable scaffolding is not a replacement for package dependencies.
Cancellation after package preparation begins may leave effects requiring
inspection. Automatic package rollback, crash recovery, adoption, cleanup and
package upgrades remain outside this increment.
