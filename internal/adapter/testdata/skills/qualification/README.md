# Skill runtime qualification

Checked 2026-11-13 on macOS arm64 with Go 1.27.3. Copilot CLI 1.0.83 discovered
and invoked the `repository-notes` example. Fresh apply and verify passed; repeat
apply and verify made no writes. Claude native discovery and invocation remain
unqualified. Offline rendering checks preserve source content and do not establish
native discovery or invocation.

From the repository root, with Python 3, Go and Copilot installed:

```sh
skill_smoke_root=$(mktemp -d)
python3 internal/adapter/testdata/skills/qualification/run.py --output "$skill_smoke_root"
```

The harness builds OpenLune, copies the example to a temporary Git repository,
and uses an isolated client home without credentials. A loopback model stub
requests the advertised skill function and checks that its authored body appears
in the next request. No paid model call or supporting script execution occurs.
Results stay in the requested output directory.

This verifies native loading, not model quality, automatic skill selection or
arbitrary client versions. To qualify Claude, repeat the example in an isolated
project and verify `/skills` discovery and `/repository-notes` invocation,
including evidence that the authored body entered the conversation.

Native references reviewed on 2026-11-13:
[Copilot skills](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#skills-reference)
and [Claude skills](https://code.claude.com/docs/en/skills).

On 2026-11-17, Antigravity CLI 1.5.10 and App 2.32.2 on macOS 26.7.3 arm64
independently loaded a workspace skill from `.agents/skills` and returned its
authored fixture marker after apply. This qualifies explicit skill use in those
surfaces; automatic selection, supporting-script execution and other client
versions remain unverified. The [native skill reference](https://antigravity.google/docs/skills/)
owns discovery and invocation behavior.

On the same host and date, Cursor 3.30.14 desktop discovered the freshly applied
workspace `.cursor/skills/cursor-handshake/SKILL.md` in its slash menu. Explicit
invocation returned the independent authored marker. Automatic selection,
supporting-script execution, other versions, CLI and cloud execution remain
unverified. See the [Cursor skill reference](https://cursor.com/docs/skills).
