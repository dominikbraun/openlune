# Native Windows implementation and qualification

Reviewed 2026-11-14 from macOS arm64 with Go 1.27.3. Windows amd64
implementation is present, but **native Windows runtime qualification is pending**.
No Windows machine was available. Docker on this host runs Linux containers;
neither those runs nor Windows cross-compilation establish native Windows support.

## Implementation and checks

The official standalone mise 2026.11.6 Windows executable is pinned by size and
SHA-256 and published as `mise.exe`. [Acquisition evidence](mise-acquisition.md)
records independent verification against the release archive. Existing Unix
acquisition paths and installation identities remain unchanged.

Windows executable lookup uses the effective PATH and PATHEXT, without falling
back from an invalid explicit path. Native binaries use Go's process API. Batch
wrappers use the system cmd.exe with AutoRun and delayed expansion disabled and
argument encoding based on [Rust's batch implementation](https://github.com/rust-lang/rust/blob/main/library/std/src/sys/args/windows.rs).
The native Node fixture exercises ordinary `%*` forwarding with empty arguments,
spaces, Unicode, quotes, trailing backslashes, percent signs and shell metacharacters.
It is compiled but has not run on Windows.

Environment keys follow Windows case semantics. Separate override layers retain
their order; conflicting aliases within one declaration fail instead of choosing
an arbitrary value. Private home/configuration directories and system paths do
not inherit contributor PATH choices. Native path handling accepts equivalent
separator/case spellings while retaining installation and source boundaries.
Saved launch checks active private AppData and default scratch roots for
redirects, without requiring missing preparation files or constraining explicit
scratch overrides. Rollback compares Windows' read-only attribute rather than
synthetic Unix modes.

Checked locally:

- Full macOS Go suite and vet, plus focused checks after final Windows-only changes.
- Full Linux Go suite and vet in a Debian 12 amd64 Docker container under
  Rosetta emulation.
- Windows amd64 test cross-compilation and vet; no Windows test executable ran.
- A real macOS Copilot CLI 1.0.83 check: fresh managed Python 3.13.9 installation,
  initialization, native MCP initialize/tools/list, explicit exposure, verify and
  zero-write reuse with mise unavailable. It passed in 27.31 seconds with one
  local model-stub request, no paid model request and no MCP tool invocation.
- Python replay syntax parsing and `git diff --check`.

These checks used base revision `0da97339c8c9264f67c1df349138934056dd5173`
plus uncommitted Windows implementation and qualification changes. Focused
provisioning/initialization/MCP regressions and Windows test compilation passed
after the final runtime-root checks. Historical Linux runtime/client evidence remains
in [Linux qualification](../linux/README.md); it does not qualify Windows.

## Native replay

On a Windows amd64 machine, install Go 1.27.3 and Git. Node on PATH enables the
real Node batch-argument roundtrip; a skipped Node test is not argument evidence.
Developer Mode or symlink privilege enables the symlink boundary tests. Their
specific missing-privilege skips must remain visible in the qualification record.

Run from PowerShell:

```powershell
& .\internal\provision\testdata\qualification\windows\replay.ps1
```

This runs focused Windows acquisition, executable/path, environment, initializer,
publication and CLI workflow tests. The CLI fixture builds OpenLune and a native
probe, uses temporary repositories and fake homes, renders both clients' native
configuration, and checks plan/apply/verify/reuse, direct and batch execution,
literal inputs, unchanged protocol bytes, missing prerequisites and preserved
edits. Rendering two configurations does not establish actual client discovery.

To exercise real tool installations and both installed clients:

```powershell
& .\internal\provision\testdata\qualification\windows\replay.ps1 -Managed -Copilot -Claude
```

These opt-in checks download packages and execute declared installers and
initializers. Copilot must be on PATH; its requests go to a local model stub.
The Claude probe also needs Python on PATH and uses `claude mcp get` to record an
actual managed MCP connection and initialize/tools/list. Both probes use isolated
client homes without contributor credentials. The Claude health command does not
establish model-visible tool availability. No paid calls or tool invocation are
intended by either fixture.

The script records OS, architecture, Go version, base revision and dirty files,
exit statuses and logs in a temporary evidence directory (or `-EvidenceDirectory`).
Retain that evidence, report skips, and investigate failures before marking the
milestone complete. The PowerShell runner and Windows client probes themselves
have not been executed here.

`-FullSuite` additionally runs every Go test. Historical tests still contain
Unix-only shell fixtures, path examples and permission assertions; the full
Windows suite is not claimed to pass. The focused tests provide native
alternatives for this change without silently skipping whole packages.

## Execution limits

- Batch wrappers control subsequent expansion and argument parsing. The encoding
  targets ordinary forwarding to modern CRT consumers such as Node; Go's legacy
  doubled-quote parser differs. Calling a native executable directly avoids the
  wrapper parser. This is not a promise for arbitrary custom batch programs.
- Batch arguments containing CR or LF cannot be represented literally by cmd.exe
  and fail before starting. Wrapper paths containing percent, caret, quote or
  line-break syntax also fail. NUL is invalid for all process arguments.
- Batch execution rejects UNC working directories before starting because cmd.exe
  otherwise changes the directory. Use a mapped drive. Safe extended DOS paths
  are normalized; extended paths that change meaning or are unsupported by the
  interpreter fail. These restrictions do not apply to direct `.exe` launches.
- Cancellation follows Go's direct-child semantics. For a wrapper that child is
  cmd.exe; descendant-tree cleanup is not provided.
- Windows chmod does not implement Unix owner-execute bits or POSIX permissions.
  Publication relies on inherited filesystem ACLs and the existing trusted-local-
  directory boundary. Rename atomicity, open-file replacement and link behavior
  still require native verification. No Windows-only guarantee is inferred from
  the macOS/Linux publication tests.

Dependency and filesystem references: [Go process API](https://pkg.go.dev/os/exec),
[Go chmod/rename](https://pkg.go.dev/os),
[cmd.exe](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/cmd),
[UNC current directories](https://devblogs.microsoft.com/oldnewthing/20070215-05/?p=28003),
and [mise Windows support](https://mise.jdx.dev/faq.html#does-mise-work-on-windows).
