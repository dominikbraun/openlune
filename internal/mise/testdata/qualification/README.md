# Increment 3a qualification evidence

Checked 2026-11-11 on macOS arm64. These checks covered downloading mise and one
package/MCP combination. They did not test Copilot CLI, Claude Code, initialization
or OpenLune's future provisioning commands. All execution used temporary directories
and a fake home, without contributor settings, a project index or a model session.

## Exact inputs and primary sources

| Input | Checked value | Source |
| --- | --- | --- |
| mise | 2026.11.6; binary reports `2026.11.6 macos-arm64 (2026-11-10)` | [Release](https://github.com/jdx/mise/releases/tag/v2026.11.6), [asset metadata](https://api.github.com/repos/jdx/mise/releases/tags/v2026.11.6) |
| Raw executable | `mise-v2026.11.6-macos-arm64`; 142276064 bytes | [Official asset](https://github.com/jdx/mise/releases/download/v2026.11.6/mise-v2026.11.6-macos-arm64) |
| SHA-256 | `8b9b3459f331bde1e7b830d829dddd7cda5a558063103e451fba9f976e91acdb` | [Official checksums](https://github.com/jdx/mise/releases/download/v2026.11.6/SHASUMS256.txt), matching GitHub asset digest |
| npm package | `@colbymchenry/codegraph@1.6.0` | [Exact registry metadata](https://registry.npmjs.org/@colbymchenry%2fcodegraph/1.6.0) |
| Launcher Node | 24.22.3 | [Official distribution](https://nodejs.org/dist/v24.22.3/) |
| Application Node | 24.16.0, shipped inside `@colbymchenry/codegraph-darwin-arm64@1.6.0` | Observed installed bundle's `node --version` |

The CodeGraph main tarball was checked against its registry SHA-512 integrity:
`sha512-nCN40MqmYxF7gH1QTKqlxJ1d2mzwhw3fzSdGV2wjnQKsymjM3JZnH/5rpGqhBkcUEom0qWq0WjDRvOZh2t8mFA==`.
Its `package.json` declares the per-platform optional dependencies at 1.6.0;
`npm-shim.js` uses the caller's Node to start the installed bundle, which contains
its own runtime. The shim also implements a GitHub download/cache fallback.

Version-pinned mise references: [configuration](https://github.com/jdx/mise/blob/v2026.11.6/docs/configuration.md)
and [settings](https://github.com/jdx/mise/blob/v2026.11.6/settings.toml).
The checked binary's `exec --help` and `lock --help` describe its execution and
native dependency-sidecar support. Live documentation may change independently.

## Reproduction setup

The acquisition integration test obtains and executes the pinned binary itself:

```sh
OPENLUNE_MISE_INTEGRATION=1 go test -v ./internal/mise -run '^TestManagedReleaseIntegration$' -count=1
```

For the package probe, use that exact digest-verified mise executable by absolute
path. Create a new temporary root with `home`, `config`, `system`, `data`, `cache`,
`state`, `managed`, and `repository` directories, plus an empty `empty.toml`.
Set only the following child-process environment (substitute the temporary root
for `<root>`); do not inherit personal `MISE_*`, npm, or project settings:

```text
PATH=/usr/bin:/bin:/usr/sbin:/sbin
HOME=<root>/home
MISE_CONFIG_DIR=<root>/config
MISE_SYSTEM_CONFIG_DIR=<root>/system
MISE_GLOBAL_CONFIG_FILE=<root>/empty.toml
MISE_SYSTEM_CONFIG_FILE=<root>/empty.toml
MISE_OVERRIDE_CONFIG_FILENAMES=openlune.mise.toml
MISE_DATA_DIR=<root>/data
MISE_CACHE_DIR=<root>/cache
MISE_STATE_DIR=<root>/state
MISE_TRUSTED_CONFIG_PATHS=<root>/managed
MISE_AUTO_INSTALL=false
MISE_YES=1
CODEGRAPH_NO_DOWNLOAD=1
CODEGRAPH_INSTALL_DIR=<root>/codegraph-cache
```

Write `<root>/managed/openlune.mise.toml`:

```toml
[tools]
node = "24.22.3"
"npm:@colbymchenry/codegraph" = "1.6.0"
```

Use explicit argument vectors, no shell command string. From `managed`, the
absolute mise executable received these arguments, with a 180-second subprocess
timeout for lock/install and 30 seconds for inspection/execution:

```text
lock --platform macos-arm64
install --locked
config ls --json
ls --json
exec --no-deps -- node -p JSON.stringify({version:process.version,unrelated:process.env.OPENLUNE_UNRELATED||null})
exec --no-deps -- codegraph --version
install --locked
```

## Observed outcomes

- Fresh resolution and locked installation succeeded. Mise's lock format 4
  recorded the Node platform URL and SHA-256. It also recorded the path and digest
  of the npm dependency lock file produced by aube. The npm installation directory
  included the suffix `1.6.0~aube~a1be254e1c51ce99`, derived from that file.
  Keep the native dependency graph; this evidence record cannot replace the lockfile.
- Repeat locked installation reported zero newly installed tools and two already
  installed. Every regular installed file kept its relative path, size and
  nanosecond modification time. This shows reuse, but does not verify every byte
  of the installed dependencies.
- Conflicting `mise.toml` files in the parent/project directories and
  `config.toml`/`mise.toml` in fake global/system directories requested Node 0.0.0
  and set `OPENLUNE_UNRELATED=must-not-load`. Configuration inspection showed only
  the controlled file and empty config. Execution reported Node v24.22.3 and
  `unrelated: null`. Those conflicting files remained unchanged.
- `codegraph --version` reported 1.6.0. The installed platform bundle's absolute
  `node --version` reported v24.16.0, distinct from the selected shim-launcher Node.
- A direct absolute `<node-install>/bin/node <package-install>/node_modules/@colbymchenry/codegraph/npm-shim.js serve --mcp`
  invocation from the empty `repository` directory completed JSON-RPC initialize
  (protocol 2024-11-05), initialized notification, and tools/list requests over
  newline-delimited stdio, then exited 0 on EOF. The server identified itself as
  codegraph 1.6.0, advertised `codegraph_explore`, and required `projectPath` for it.
  The repository remained empty; no initializer or tool query ran.
- The current [MCP documentation](https://colbymchenry.github.io/codegraph/reference/mcp-server/)
  describes no tools without an index. The checked 1.6.0 runtime advertised tools
  for querying other indexed projects. Do not treat live documentation as the
  exact release's observed behavior.
- With the npm installation temporarily renamed out of the way and a marker
  `codegraph` executable added to the controlled PATH, `mise exec --no-deps --
  codegraph --version` warned about the missing installation **and executed the
  marker successfully**, despite `MISE_AUTO_INSTALL=false`. The directory was
  restored afterward. No managed launcher should rely on that command alone.
- `--no-config exec --no-deps node@24.22.3 npm:@colbymchenry/codegraph@1.6.0 --
  codegraph --version` also missed the sidecar-derived installed identity and
  attempted PATH fallback. Plain version arguments did not retain the native
  dependency-lock context used at installation.
- With only the platform bundle temporarily renamed, direct Node/shim execution
  exited 1. It reported that downloads were disabled and did not create its private
  fallback cache. Restore the bundle after testing. The shim checks an existing
  cache before checking the download-disabled flag. Slice 3b therefore also needs
  to verify the installed bundle and isolate that cache.

These checks identify a backend, runtime and launch combination to try in 3b.
They do not implement OpenLune's package or launch records or test other package
versions and platforms. They also do not prove offline installation, initialize
CodeGraph, query an actual index or show MCP discovery in an AI client.
