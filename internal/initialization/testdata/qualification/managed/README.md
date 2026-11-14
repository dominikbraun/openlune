# Increment 7a managed initialization qualification

Historical evidence: the lock assertions and replay commands below describe the
implementation at the recorded date. Current normal installation, local reuse and
initialization checks are recorded in [7d installation and initialization qualification](../../../../provision/testdata/qualification/7d-installation.md).

Checked on 2026-11-14 with a development OpenLune build, Go 1.27.3 and macOS
arm64 (`Darwin/arm64`). The [captured results](evidence.json) identify the binary
by SHA-256 and record CLI commands, stdout, stderr, exit statuses, installation
paths, managed command lookup, native lock digests and assertions.

The [replay script](run.py) runs the real TypeScript 5.9.3 initializer through
the existing managed installation and initialization workflow. It uses mise
2026.11.6 and Node 24.22.3. It installs both tools into each temporary checkout's
private storage. It downloads and executes package/backend code; it is an opt-in
qualification check, outside ordinary offline tests.

## Documented interfaces and recipe

Sources checked on 2026-11-14:

- The official [TypeScript CLI reference](https://www.typescriptlang.org/docs/handbook/compiler-options.html)
  documents `tsc --init` creating `tsconfig.json` in the current directory.
  The [TypeScript 5.9 release notes](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-5-9.html)
  describe that version's generated configuration.
- The [TypeScript 5.9.3 package declaration](https://github.com/microsoft/TypeScript/blob/v5.9.3/package.json)
  exports `tsc` and requires Node >=14.17.
- The official [mise npm backend guide](https://mise.jdx.dev/dev-tools/backends/npm.html)
  documents `npm:<package>` identifiers, isolated package installs, aube and an
  explicit Node requirement for CLIs that use Node. The current guide describes
  mise 2026.11.8; this check executes OpenLune's pinned 2026.11.6 and records its
  actual results instead of assuming every current-guide feature is present.

The harness writes this initial `openlune/manifest.yaml` in a new temporary
repository:

```yaml
version: "0.1"
mcp:
  typescript:
    name: copilot-typescript
    transport: stdio
    command: node
    args: [--version]
    install:
      tools:
        - tool: node
          version: "24.22.3"
        - tool: npm:typescript
          version: "5.9.3"
    initialize:
      command: tsc
      args: [--init]
```

`node --version` is a saved server placeholder, so this recipe tests initialization
rather than MCP protocol behavior. The distinct `tsc` initializer forces real
`mise which tsc` command preparation instead of reusing the saved server command.
The checked lookup record points into the npm TypeScript installation.

Each OpenLune process receives only an empty temporary `HOME` and
`PATH=/usr/bin:/bin:/usr/sbin:/sbin`. Managed initialization receives the controlled
private environment saved from mise; it does not inherit that CLI home. No personal
mise, npm, AI-client or repository configuration is used. No AI client or model
is invoked.

## Observed results

1. Offline `plan --client copilot-cli --plain` created neither managed provision
   storage nor `tsconfig.json`.
2. Fresh `apply --client copilot-cli --yes --plain` resolved the recipe, installed
   it locked, prepared the distinct `tsc` command and ran `tsc --init` from the
   repository root. It created `tsconfig.json`, saved a successful attempt and
   published the shared lock, local MCP binding, native entry and ownership.
   Direct checked executables reported `v24.22.3` and `Version 5.9.3`.
3. Unchanged apply and verify succeeded. Every regular file's SHA-256, mode and
   modification time, and every symlink target, remained unchanged, including
   installed tools, native locks, attempts and generated configuration.
4. Changing initializer arguments to `[--init, --strict]` made ordinary apply
   fail without writes and require explicit rerun. After manually removing the
   initializer-owned `tsconfig.json`, `--rerun-init typescript` succeeded and
   recreated it. This cleanup avoids TypeScript's existing-config rejection;
   OpenLune does not remove or repair initializer effects.
5. A second manifest used identical recipe and initialization settings with
   native name `claude-typescript`. Applying Claude Code reused the successful
   attempt. Its bytes, mode and modification time, and those of `tsconfig.json`,
   remained unchanged while the second client's configuration was published.
   Claude verify succeeded. Distinct native names avoid the clients' incompatible
   native entry formats colliding at one key.
6. Removing `tsconfig.json` then applying unchanged reused success and did not
   recreate it. Explicit `--rerun-init typescript` recreated it. This demonstrates
   that reuse tracks reviewed inputs and successful attempts, not output presence.
7. A separate fresh checkout used
   `[--init, --openlune-deliberate-invalid-option]`. TypeScript exited nonzero,
   the attempt became `failed`, and apply published no shared lock, MCP binding,
   native `.mcp.json` or ownership. Installation and lookup preparation remained.
   No `tsconfig.json` was created.
8. Ordinary apply after failure required explicit retry and changed no files.
   Correcting the arguments to `[--init]` and applying with
   `--retry-init typescript --yes` reused the installed environment, initialized,
   saved success and published configuration. Verify succeeded.

The native lock set contains `mise.lock` plus npm `aube-lock.yaml` and
`package.json` sidecars. The native main lock records the Node archive checksum
and aube sidecar digest. OpenLune preserves their bytes without interpreting
backend resolution or dependency semantics. This qualification does not claim
universal package provenance or transitive integrity guarantees.

No production defect was demonstrated, so this milestone adds qualification
evidence and a replay harness without changing production behavior or validation.
The initial sandbox attempt could not resolve `github.com`; the successful check
ran with authorized network access.

## Repeat and cleanup

From the source root, with Go and Python 3 installed and network access available:

```sh
GOCACHE=/tmp/openlune-increment7-go-cache go build -buildvcs=false -o /tmp/openlune-7a ./cmd/openlune
python3 internal/initialization/testdata/qualification/managed/run.py /tmp/openlune-7a /tmp/openlune-7a-evidence.json
```

The harness uses two fresh temporary repositories and removes both, their
downloaded mise executables, packages, generated configuration and fake home
after completion or failure. It writes evidence to the requested path after each
CLI invocation so a failed run retains diagnostics. Remove the built binary and
evidence from `/tmp` when no longer needed; the build cache is separate from
qualification state. The harness never changes the source checkout or personal
configuration.

These results qualify this managed initializer, versions and host only. They
complement the [external Git check](../README.md). They do not qualify AI-client
discovery, MCP protocol handling, other packages, backends or hosts, concurrent
apply, descendant supervision, crash recovery or automatic cleanup of initializer
effects. Installed-file contents and initializer output presence are not audited
by production reuse. Cancellation and publication guards retain their separate
offline regression coverage.
