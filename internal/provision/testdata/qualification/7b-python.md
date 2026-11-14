# Increment 7b: Python package provisioning

Historical evidence for the removed locked workflow. The
[normal-installation checks](7d-installation.md) supersede its resolver limitation;
the [increment 8 checks](increment8/README.md) cover the later contributor workflow.
The commands below reproduce the recorded implementation, not current requirements.

Checked 2026-11-14 on macOS arm64 with Go 1.27.3 and digest-verified mise
2026.11.6. This adds a Python application installed with pipx to the earlier
mixed Node/Python/npm and native jq checks. HTTPie is a command-line HTTP client
with Python dependencies; no AI client, MCP server or initializer ran.

## Successful recipe

The final opt-in `TestPythonPackageIntegration` run passed in 22.39 seconds.
The graph-prerequisite probes below passed in 31.68 seconds; the combined package
run took 54.384 seconds. The successful recipe uses the existing tool/version
interface:

```yaml
tools:
  - tool: python
    version: 3.13.9
  - tool: pipx
    version: 1.8.0
  - tool: pypi:httpie[uvx=false]
    version: 3.2.4
```

The saved launch command is `http`, with arguments `[--version]` and no declared
environment overrides. The inline selector is documented mise syntax. OpenLune
passes it literally; mise records the package as `pypi:httpie` with
`options.uvx = "false"`. No new manifest fields or backend-specific production
rules were added.

Mise reported three installations under the private environment's `data/installs/`:

| Reported tool | Resolved version | Relative installation root |
| --- | --- | --- |
| `python` | `3.13.9` | `data/installs/python/3.13.9` |
| `pipx` | `1.8.0` | `data/installs/pipx/1.8.0` |
| `pypi:httpie` | `3.2.4` | `data/installs/pypi-httpie/3.2.4` |

Resolution produced one native file, format-4 `mise.lock`, with 1,056 bytes and
SHA-256 `d9a1138c5ce485231aa899bbb6ac65cec4ca2e5ccfd0d245c9326ec3f6ff513b`.
No dependency sidecars were produced. The native lock pins HTTPie 3.2.4 and its
installer option, but contains no HTTPie artifact hash or transitive dependency
graph. Pipx resolves and installs those dependencies. This recipe therefore does
not establish transitive reproducibility or integrity from the saved lock.

The same native lock records these download inputs:

| Tool | Artifact | SHA-256 |
| --- | --- | --- |
| Python | `cpython-3.13.9+20251120-aarch64-apple-darwin-install_only_stripped.tar.gz` | `29d38bd5fbe267b37cecac990015c662796edcf51c2f5e321d59ec06a1850816` |
| pipx | `pipx.pyz`, release `1.8.0` | `b9eabd835dffe0677e36bd99416fc9837c592bd8c079235379bed3dfe043c601` |

The test round-tripped the portable version-2 lock without changing its native
paths, bytes or hashes. Locked fresh installation succeeded. The integration
checked unchanged native lock bytes before publishing its version-4 launch
record. With the entire managed mise directory moved aside, saved direct launch
printed `3.2.4`. Unchanged installation reuse made no acquisition calls and kept
all storage paths, sizes, modes and nanosecond modification times unchanged.

Hiding the saved executable, then each of the three installation roots in turn,
caused both direct launch and reuse to fail. These checks produced no server
output, acquisition calls or storage writes. Mise remained unavailable throughout.
They exercise private storage and saved path compatibility, not installed-file
auditing or an operating-system sandbox.

## Graph-lock preparation gap

Two additional fresh-store probes used the same Python and HTTPie versions with
the plain `pypi:httpie` selector: one declared uv 0.12.10, the other pipx 1.8.0.
Both resolved only the main lock. Both locked installations installed Python and
the declared installer, then rejected HTTPie with:

```text
pypi:httpie has no uv dependency graph; run `mise lock`
```

No launch record was published. Partial runtime/installer files remained until
the temporary test stores were removed. The uv variant's native lock was 1,045
bytes, SHA-256 `5669f0d92f30ef63636fa6dc1bf1f708dcefaff103e8260ebd75e74310dc6544`.
The pipx variant's native lock was 1,011 bytes, SHA-256
`b1377adb0041ffc464a8bbdd1f86e7b7988f0d96eb4ffe7f50ebca326f349fc4`.

Mise documents that graph resolution needs uv 0.12.10 or newer installed. Merely
declaring it in an empty private store does not prepare it during `mise lock`.
The plain selector retains the backend's default uv behavior even when only pipx
is declared. Explicit `uvx=false` selects the tested version-only pipx route.

At the time, OpenLune's resolution operation installed no requested tools and removed
its temporary environment. Preparing graph resolvers before that operation was an
implementation gap for this recipe. It was not evidence against every Python
package or backend. No graph files were fabricated, interpreted or weakened, and
no installation was silently retried without `--locked`. General graph-resolver
preparation was not implemented. Existing npm sidecar evidence remains separate.
OpenLune subsequently removed locking instead of adding resolver preparation.

The needed pipx setting is already representable in the supported inline tool
selector. These checks establish no need for a separate backend options schema.

## Reproduction and sources

Run from the repository:

```sh
OPENLUNE_PROVISION_INTEGRATION=1 go test -v ./internal/provision -run '^(TestPythonPackageIntegration|TestPythonGraphPrerequisiteIntegration)$' -count=1
```

The graph-prerequisite test passes when it observes the documented failure and
absence of a launch record. Both tests download and execute package/backend code.
Ordinary tests skip them. Every recipe uses a fresh temporary private store,
controlled configuration and fake home. Only the verified mise binary may be
imported using `OPENLUNE_TEST_MISE_BINARY=/absolute/path/to/mise`; no tool caches,
installations or locks are imported. Each case has an eight-minute deadline.
The recorded checks used `/tmp/openlune-7b/mise` after acquiring and verifying it
with the existing downloader. Initial sandbox DNS failure required network access;
it is not a recipe result. Temporary tool stores were removed by the tests.

Official interfaces reviewed on 2026-11-14:

- [Mise 2026.11.6 Python backend](https://github.com/jdx/mise/blob/v2026.11.6/docs/dev-tools/backends/pypi.md): isolated applications, explicit interpreter/installer requirements, inline options and pipx version-only limits.
- [Mise 2026.11.6 locks](https://github.com/jdx/mise/blob/v2026.11.6/docs/dev-tools/mise-lock.md): opaque native graphs, installed uv prerequisite, backend integrity differences and locked installs requiring downloads.
- [Mise 2026.11.6 Python backend implementation](https://github.com/jdx/mise/blob/v2026.11.6/src/backend/pipx.rs): supported discovery and installer behavior. Mise owns these rules.
- [HTTPie installation](https://httpie.io/docs/cli/installation) and [pipx 1.8.0 package metadata](https://pypi.org/pypi/pipx/1.8.0/json): the application's Python distribution and installer version.

These observations qualify only the recorded host and recipe. Saved records do
not audit installed file contents or prove package origin. They do not establish
offline installation, a working MCP server, client discovery or initialization.
