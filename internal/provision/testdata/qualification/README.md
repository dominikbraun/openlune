# Increment 3b qualification evidence

Historical evidence: the lock assertions and replay commands below describe the
implementation at the recorded date. Current normal installation, local reuse and
initialization checks are recorded in [7d installation qualification](7d-installation.md).
The [increment 8 checks](increment8/README.md) cover launch-only reuse, compatible
updates, acquisition retry and the simplified contributor workflow.


The later [increment 7b check](7b-python.md) qualifies Python/HTTPie through pipx
with the then-current version-4 launch records and records the uv resolution limitation.
The results below retain the original increment 3b execution context.

Checked 2026-11-12 on macOS arm64 with Go 1.27.3. These checks exercise tool
resolution, native locks, discovery and local launch records in `internal/provision`.
OpenLune passes tool and version requests to mise without interpreting them.
Callers supply tool identifiers, runtime requirements and launch settings;
production code does not limit them to the examples tested here.

These 3b checks ran no AI client or initializer. The later
[3c workflow](../../../cli/testdata/qualification/README.md) connects manifest and
CLI declarations to these services and records a separate native client smoke check.

The checks were rerun after extracting `mise.Client` on 2026-11-12. Both real tests
passed: the mixed installation recorded three native files and 9,140 inventory
entries, completed the MCP handshake and reused without writes; native jq also
launched and reused successfully. Both worked with the managed mise binary moved
away. After that refactor, the integration owned commands and response decoding,
while provisioning owned launch records, file inventories and reuse. At that time,
offline compatibility fixtures also confirmed that pre-refactor version-2 locks
and version-3 launch records kept their encoding and installation identities.

The real checks above describe the earlier inventory-based implementation. The
current implementation writes version-4 launch records and defers installed-file
audits. It checks saved locks, environment, installation roots and executable
paths. Version-3 records require manual inspection and reinstallation. Portable
version-2 locks retain their encoding and installation identities. Offline tests
cover the reduced checks; real qualification has not been rerun for this change.

## Inputs and reproduction

All real checks use digest-verified mise 2026.11.6, with the
[3a acquisition inputs and primary sources](../../../mise/testdata/qualification/README.md).
The official binary SHA-256 is
`8b9b3459f331bde1e7b830d829dddd7cda5a558063103e451fba9f976e91acdb`.

The mixed recipe declares three tools:

| Mise identifier | Version request | Observed version |
| --- | --- | --- |
| `node` | `24.22.3` | v24.22.3 |
| `npm:@colbymchenry/codegraph` | `1.6.0` | 1.6.0 |
| `python` | `3.13.9` | Python 3.13.9 |

CodeGraph additionally contains a bundled Node v24.16.0, independently of the
explicit Node tool. Python's mise-selected archive was
`cpython-3.13.9+20251120-aarch64-apple-darwin-install_only_stripped.tar.gz`.
The native recipe declares only `jq` at `1.8.1`; mise selects its backend and
reports `jq-1.8.1` at execution. OpenLune supplies no runtime for this recipe.

Run from the repository:

```sh
OPENLUNE_PROVISION_INTEGRATION=1 go test -v ./internal/provision -run '^(TestLockedProvisionIntegration|TestNativeToolIntegration)$' -count=1
```

These opt-in tests download and execute tool/package code. Ordinary tests use
fakes and need no network. `OPENLUNE_TEST_MISE_BINARY=/absolute/path/to/mise` may
import a previously downloaded binary into each fresh test store; the downloader
still verifies its pinned size, SHA-256 and mode. This option was used for the
recorded checks. No existing tool installations, caches, locks or local launch
records were imported.

Each test uses temporary private storage, a fake home and controlled configuration.
The mixed check sets conflicting inherited `MISE_DATA_DIR` and `NODE_OPTIONS`
values. Parent `openlune.mise.toml`, `.miserc.toml` and `.tool-versions` files also
request conflicting tools. The supplied environment excludes inherited values,
and configuration search stops at the resolved environment directory. None of
the conflicting settings are loaded. See the
[storage and environment contract](../../../../ARCHITECTURE.md#installation-and-launch).
The overall timeouts are six minutes for mixed/MCP and four minutes for native jq.

The process interface is identical for both recipes:

```text
lock --platform macos-arm64
install --locked
ls --json
where <each declared tool identifier>
which <declared command>
env --json
```

There are no runtime-specific `which` calls or installation commands. The pinned
sources describe [tool listing](https://github.com/jdx/mise/blob/v2026.11.6/src/cli/ls.rs),
[executable discovery](https://github.com/jdx/mise/blob/v2026.11.6/src/cli/which.rs),
[environment JSON](https://github.com/jdx/mise/blob/v2026.11.6/src/cli/env.rs) and
[native locks/sidecars](https://github.com/jdx/mise/blob/v2026.11.6/docs/dev-tools/mise-lock.md).

## Observed outcomes

- Mise resolved and installed all three tools in the mixed recipe. Encoding and
  decoding the version-2 portable lock kept three native files: mise's format-4
  `mise.lock` and two npm dependency lock files. Paths and bytes stayed unchanged,
  preserving runtime URLs, checksums and the dependency graph without parsing
  native content. The npm root kept the suffix mise derived from its dependency lock.
- The mixed launch record inventoried 9,140 entries across all three tool roots.
  `mise ls --json` supplied resolved versions and installation paths. Each `where`
  result mapped an original requirement to one of those roots. Only `which codegraph`
  looked up an executable. OpenLune kept the PATH order from `env --json` without
  choosing an interpreter itself.
- The package executable is a mise/aube `node_modules/.bin/codegraph` shell
  wrapper. Direct execution reported 1.6.0; the explicit and bundled Node
  executables reported their distinct versions. Python reported 3.13.9 and
  successfully imported `fractions` and `http.server` in the applied environment.
- The mixed fixture explicitly sets `CODEGRAPH_NO_DOWNLOAD=1` and
  `PYTHONDONTWRITEBYTECODE=1`. The latter keeps Python imports from mutating its
  installed files, as required by full-file drift checks. A separate bounded
  probe without that flag generated 60 new bytecode files and touched three
  existing files. OpenLune does not infer or set either variable.
- Python's native archive included mode 0775 launch scripts. OpenLune accepted
  those native modes, recorded them and did not chmod the installation. The
  containing private environment is created with mode 0700.
- After installation, the mixed test moved the entire managed mise directory
  aside. `provision.Run` validated its version-3 saved record and launched from
  an empty temporary repository. JSON-RPC initialize (protocol 2024-11-05),
  initialized notification and tools/list succeeded. The server reported
  CodeGraph 1.6.0 and advertised `codegraph_explore`; it exited successfully on
  stdin EOF. No index, tool query or initializer ran; the repository stayed empty.
- Unchanged mixed reuse made no calls to the executable acquisition function.
  All storage entries kept their paths, sizes, modes and nanosecond modification times, showing
  no writes. Verification also checked every saved file hash again. Hiding each
  declared tool root or the bundled platform package caused launch validation to
  fail. No downloader or package manager ran. CodeGraph's fallback cache stayed absent.
- The native jq recipe resolved with only `mise.lock`, installed successfully,
  and executed directly through `provision.Run` with managed mise unavailable.
  No Node/Python runtime or runtime-specific query was declared or injected.
  Repeat installation reused the record with zero mise calls or file writes.

## Offline coverage and limits

Focused offline tests cover the integration and provisioning separately. Tests
inside `internal/mise` supply command results through a private execution function
and check configuration, native locks and response decoding. Provisioning tests
use the concrete client with an offline fixture executable and check storage,
validation, records, launch and reuse.

Together they cover:

- Single native tools, Python/PyPI-style recipes, mixed or future backends, and
  twenty-tool recipes. Selectors that are not semantic versions pass through to mise.
- Additional installations reported by mise, binary dependency lock files with
  arbitrary names, and missing sidecars. Backend-specific listing fields are allowed.
- Literal TOML and launch settings, and copies that callers can change independently.
- Links between tool roots, native file modes, failed or malformed discovery, and
  mappings from requirements to installations.
- Missing installation roots or executables, unsafe launch paths, changed state
  or configuration, cancellation and partial installs.
- Package-managed edits and caches without inventory checks or implicit repair.
- Invalid launch or reuse failing without writes or process execution.

These checks cover the recorded host and tool combinations. They do not establish
compatibility with every backend. Mise's backend determines lock and integrity
coverage, including transitive dependencies. Some locks pin only top-level versions.

Installed-file auditing is deferred. Edits, additions or missing files within
existing installation roots can go undetected. External installation roots and
executable or PATH links outside recorded private tool roots are unsupported.

There is no automatic repair, filesystem or network sandbox, or independent proof
of package origin. The tests do not prove fully offline installation. The service
does not coordinate processes or protect against hostile concurrent changes.
The separate 3c evidence records native AI-client launch and repeat apply; it
does not expand these 3b package/backend qualification claims.
