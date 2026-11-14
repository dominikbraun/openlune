# Skill runtime qualification

Checked 2026-11-13 on macOS arm64 with Go 1.27.3. Copilot CLI 1.0.83 discovered
and invoked the `repository-notes` example. Fresh apply and verify passed; repeat
apply and verify made no writes. Claude native discovery and invocation remain
unqualified. The documentation-backed rendering fixtures cover different client
versions and are separate from this runtime check.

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
