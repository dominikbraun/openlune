# Windows mise acquisition evidence

On 2026-11-14, the official GitHub release API supplied the recorded sizes and
SHA-256 digests. The Windows x64 ZIP was downloaded independently with curl;
Python hashlib and zipfile verified its complete bytes and the complete extracted
`mise/bin/mise.exe`. The executable matched the separately published raw `.exe`
asset metadata. The machine-readable results are in `mise-acquisition.json`.

OpenLune downloads the official raw `.exe` asset and publishes it as `mise.exe`,
using its pinned executable digest and size. It does not extract archives.
The ZIP also distributes a shim executable and documentation; the raw executable
is an official standalone release asset. Downloaded binaries are not retained here.

This establishes release provenance and archive layout, not native Windows runtime
qualification, package installation, client discovery, or filesystem behavior.
