# Increment 5c skill qualification

Checked on 2026-11-13 using a development build of milestone 5c on macOS arm64
with Go 1.27.3. **Copilot CLI 1.0.83 passed native discovery and invocation** for
the `repository-notes` example. Claude Code was unavailable on PATH, so its native
discovery and invocation remain unqualified. Both clients have offline workflow
coverage for publication, ownership, executable intent and retained files.

The [evidence record](evidence.json) records the successful run and the earlier
failed probes. The rendering references for Copilot 1.0.107 and Claude 2.1.318
remain documentation-backed fixtures; this run does not qualify those versions.

## Reproduce the isolated Copilot check

From the repository root, with Python 3, Go and Copilot installed:

```sh
skill_smoke_root=$(mktemp -d)
python3 internal/adapter/testdata/skills/qualification/run.py --output "$skill_smoke_root"
```

The harness builds OpenLune, copies `examples/skills` to a temporary Git
repository, and uses a new fake home and `COPILOT_HOME`. It sets offline,
no-auto-update and telemetry-disabled options and inherits no credentials. It
trusts only that temporary repository. The local HTTP stub binds to loopback;
the host must permit that listener. No paid model call is made.

The version comes from that same isolated environment. A normal home-backed
launcher can select a different cached release; this check used bundled 1.0.83.

The harness first runs plan, fresh apply and verify, then:

```text
copilot --no-auto-update skill list --json
copilot --no-auto-update --disable-builtin-mcps --no-custom-instructions --no-ask-user -p "Invoke the repository-notes skill, then reply with the smoke result. Do not use shell or run scripts."
```

The stub uses the `skill` function and its `skill` string argument as advertised
in the client's request. It asks the native client to invoke `repository-notes`,
then returns a fixed response. The harness checks that the next model request
contains a complete authored body sentence that was absent before invocation.
This checks actual native skill loading rather than inferring it from a model's
answer. It does not test model quality or execute supporting scripts.

Finally, repeat apply and verify must leave file contents, permissions and
nanosecond modification times unchanged. Detailed requests and discovery output
stay in the temporary directory, alongside a machine-readable run record.

Observed results:

- Fresh apply published three separately owned files; verify passed.
- Copilot listed `repository-notes` as an enabled project skill under the generated
  `.github/skills/repository-notes` directory.
- The stub requested the native `skill` function once. The next request contained
  the authored skill body, and the client completed against the local stub.
- The provider received two requests. Repeat apply and verify made zero writes.
- No credentials or paid provider were used. Script behavior, automatic selection,
  broader native names and other execution contexts remain unqualified.

Earlier probes did not qualify invocation: the sandbox initially blocked the
loopback listener; a fixed-response stub did not request skill loading for a
slash-like programmatic prompt; the first tool-calling stub incorrectly assumed
every advertised tool used the function-tool shape. The final harness filters
the reported function tools and explicitly invokes the advertised skill function.
These were test-environment and harness limitations, not manifest rejections.

## Claude Code discovery and invocation procedure — not run

Use the [local example](../../../../../examples/skills/README.md) in a temporary
Git repository. Give Claude an isolated `HOME` and `CLAUDE_CONFIG_DIR`, and pass
no provider credentials from the normal environment. Record the exact installed
`claude --version`, host and launch context. Apply and verify with
`--client claude-code`, then start Claude from that temporary repository.

Inspect `/skills` and confirm `repository-notes` resolves to
`.claude/skills/repository-notes/SKILL.md`. Invoke `/repository-notes smoke check`.
For an execution claim, use a controlled provider or model context that can show
the authored body entering the conversation. Do not infer successful invocation
from a generic answer, the presence of a file, or OpenLune verify alone. Record
whether supporting files were read or scripts executed separately.

Repeat apply and verify and compare managed file contents, owner-execute bits and
modification times. Record any unavailable check or failure. The corresponding
runtime claims remain unqualified until a successful actual run is recorded.

Native interfaces are documented in the
[Copilot skills reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#skills-reference)
and [Claude skills reference](https://code.claude.com/docs/en/skills), reviewed on
2026-11-13. The observed client version and context above bound this evidence.
