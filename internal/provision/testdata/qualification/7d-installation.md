# Normal installation and local reuse qualification

Checked on 2026-11-14 on macOS arm64 (`Darwin/arm64`) with Go 1.27.3 and
mise 2026.11.6. These checks qualify the installation and initialization workflows
without OpenLune-managed dependency locks. They use temporary repositories and an
empty home. No contributor configuration is used and no AI model call is made.

The [CLI evidence](7d-evidence.json) and
[initialization evidence](7d-initialization-evidence.json) record executable
SHA-256 values, commands, exit statuses, output, observed versions and assertions.
Temporary paths are replaced with `$SANDBOX`. All temporary repositories, private
installations and fake homes are removed after the checks.

## Supported dependency interface

The pinned [mise install reference](https://github.com/jdx/mise/blob/v2026.11.6/docs/cli/install.md)
specifies that `mise install` with no tool arguments installs the tools requested
by its configuration. The pinned
[Python backend guide](https://github.com/jdx/mise/blob/v2026.11.6/docs/dev-tools/backends/pypi.md)
documents uv and pipx installation, ordering of configured installer/interpreter
prerequisites, and normal version-only installation without a dependency graph.
Both sources were read on 2026-11-14. OpenLune writes the ordered declared tool
requirements as literal configuration and invokes normal `mise install`.
It neither prepares a resolver separately nor interprets mise's dependency metadata.

The declared recipes were:

| Recipe | Requested tools | Saved launch | Observed output |
| --- | --- | --- | --- |
| Default uv-backed Python | `python` 3.13.9, `uv` 0.12.10, `pypi:httpie` 3.2.4 | `http --version` | `3.2.4` |
| npm and managed initialization | `node` 24.22.3, `npm:typescript` 5.9.3 | `node --version` | `v24.22.3` |
| Native tool | `jq` 1.8.1 | `jq --version` | `jq-1.8.1` |

The Python recipe uses the default uv route, with no `[uvx=false]` selector.
The earlier failure under locked installation is preserved as
[historical evidence](7b-python.md); it does not describe the current workflow.

## CLI gate

Replay explicitly; this downloads mise and runs package/backend code:

```sh
GOCACHE=/tmp/openlune-increment7-go-cache go build -o /tmp/openlune-installation ./cmd/openlune
python3 internal/provision/testdata/qualification/7d-run.py \
  /tmp/openlune-installation /tmp/openlune-installation-evidence.json
```

Each recipe passed fresh offline plan, approved apply, saved direct launch,
verify and unchanged apply. Plan acquired no mise or packages. The saved output
matched the requested version. Fresh npm apply also prepared a separate managed
`tsc` command and ran `tsc --init`, creating `tsconfig.json` before publishing
configuration.

For each recipe, the check moved the managed mise executable away and repeated
apply and saved launch. Every regular file's SHA-256, mode and modification time,
and every symbolic link's target, remained unchanged. Verify also preserved the
same snapshot. A deliberately malformed old `openlune.lock` remained unchanged.
The check then hid the saved executable: launch and verify failed without writes
or reacquiring mise. Local launch records use version 5 and contain declared
installation inputs and observed installations, with no embedded portable lock.

## Initialization gate

The [separate replay](7d-initialization-run.py) repeats the full managed TypeScript
workflow using normal installation:

```sh
python3 internal/provision/testdata/qualification/7d-initialization-run.py \
  /tmp/openlune-installation /tmp/openlune-initialization-evidence.json
```

Passed: fresh `tsc --init`, unchanged zero-write apply and verify, second-client
success reuse without changing the attempt or generated output, changed-input
rerun, forced unchanged rerun, and a deliberately invalid TypeScript argument.
The failure saved a failed attempt and prevented new native configuration,
MCP bindings and ownership. Ordinary apply did not retry it. Correcting the
arguments and supplying `--retry-init typescript` ran successfully. Removing
`tsconfig.json` alone did not cause implicit initialization; explicit rerun was
required to recreate it. Observed versions were Node `v24.22.3` and TypeScript
`Version 5.9.3`.

## Existing recipe regression

The opt-in Go checks retain the earlier mixed runtime recipe and native tool
coverage while using normal installation:

```sh
OPENLUNE_PROVISION_INTEGRATION=1 \
  GOCACHE=/tmp/openlune-increment7-go-cache \
  go test ./internal/provision \
  -run 'TestProvisionIntegration|TestNativeToolIntegration|TestPythonPackageIntegration' \
  -v -count=1 -timeout 20m
```

The mixed recipe requests Node 24.22.3, Python 3.13.9 and npm CodeGraph 1.6.0.
Its direct version checks, Python library imports and MCP initialize/tools-list
exchange passed. CodeGraph's package-provided bundled Node reported `v24.16.0`;
the explicitly declared Node separately reported `v24.22.3`. OpenLune preserves
the package's launcher and does not substitute an interpreter. The recipe sets
`CODEGRAPH_NO_DOWNLOAD=1` and `PYTHONDONTWRITEBYTECODE=1` as ordinary declared
values. Saved direct launch and zero-write reuse worked with mise unavailable.
Missing installation roots failed offline. The Python and native checks also
covered saved launch and unchanged reuse; Python covered missing executable and
every reported installation root. The [captured Go output](7d-integration.txt)
records results and observed versions.

## Limits

These results qualify the listed recipes on macOS arm64. They do not qualify
other hosts, arbitrary packages/options, AI-client discovery, effective client
permissions, or MCP protocol behavior for the version-only HTTPie, TypeScript and
jq placeholders. The mixed CodeGraph check performs a direct MCP exchange and
runs no AI client.

New installations may resolve different dependencies from the same declarations.
Local reuse preserves a working environment without upgrading moving selectors;
it does not provide cross-checkout dependency reproducibility or audit installed
file contents. Mise may keep internal metadata during installation; OpenLune does
not capture, validate or publish it as a dependency lock.

Offline tests additionally cover changed recipes, moving-selector reuse, literal
selectors/arguments/environment, publication rollback, refusal and cancellation,
review-time changes, installation/initialization failure, retained shared-client
claims, old lock paths, and explicit repair of legacy lock-derived state. The
[repair contract](../../../../ARCHITECTURE.md#legacy-installation-repair) requires
inspection and preserves ownership and initializer attempts; no initializer is
silently rerun as a side effect of replacing an old local installation.
