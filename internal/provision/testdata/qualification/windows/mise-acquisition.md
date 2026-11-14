# Windows mise acquisition evidence

On 2026-11-14, the official GitHub release API supplied the recorded sizes and
SHA-256 digests. The Windows x64 ZIP was downloaded independently with curl;
Python hashlib and zipfile verified its complete bytes and the complete extracted
`mise/bin/mise.exe`. The executable matched the separately published raw `.exe`
asset metadata. Verified assets from the
[official release](https://github.com/jdx/mise/releases/tag/v2026.11.6):

| Asset | Bytes | SHA-256 |
| --- | ---: | --- |
| `mise-v2026.11.6-windows-x64.exe` | 253959288 | `7c47026a1eba747411ea23cab9ee60223b2dff190e000ff300d4b3c851fe211f` |
| `mise-v2026.11.6-windows-x64.zip` | 86056511 | `9955a54007f7eb1a06e97c1e38e5faf442cdb577376761375d0618d01ad982ab` |

OpenLune downloads the official raw `.exe` asset and publishes it as `mise.exe`,
using its pinned executable digest and size. It does not extract archives.
The ZIP also distributes a shim executable and documentation; the raw executable
is an official standalone release asset. Downloaded binaries are not retained here.

This establishes release provenance and archive layout, not native Windows runtime
qualification, package installation, client discovery, or filesystem behavior.
