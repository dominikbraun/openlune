# Native skill reference fixtures

These fixtures attribute skill rendering to the Copilot CLI 1.0.107 and Claude
Code 2.1.318 release references. Sources were reviewed on 2026-11-13; live
documentation may describe newer releases. Each version directory contains the
expected native files for renderer tests. No client was executed for these fixtures.

`source/` is a loader fixture with two skills, independent resource IDs and native
names, folded YAML, source comments, CRLF metadata, an executable script, a binary
asset and supporting Markdown. Native directories use resource IDs. Tests compare
every rendered byte and owner-execute requirement with these native files.
Compiling never writes files or runs the script or dynamic-context command.

The [Copilot skills reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#skills-reference)
defines metadata and project locations. The
[skill guide](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills)
describes supporting files. The
[Claude skills reference](https://code.claude.com/docs/en/skills)
defines native names, directory aliases, reserved locations, invocation defaults,
supporting files and client content expansion.

Tests cover client limits and exact path/command collisions separately from
invalid loader declarations. They preserve valid broader names, long Claude
descriptions, native content and binary files. They do not infer client name
normalization or prove discovery isolation. Milestone 5c adds offline publication,
permission-aware ownership, retention and rollback coverage for both clients.
The separate [qualification record](qualification/README.md) covers the actual
Copilot CLI 1.0.83 smoke run; it does not qualify these newer reference versions.

To inspect the CLI preview from the repository root, build the executable and copy
the source fixture to a temporary directory:

```sh
go build -o /tmp/openlune ./cmd/openlune
skill_preview_root=$(mktemp -d)
cp -R internal/adapter/testdata/skills/source/. "$skill_preview_root/"
/tmp/openlune plan -C "$skill_preview_root" --client copilot-cli --details
/tmp/openlune plan -C "$skill_preview_root" --client claude-code --details
```

These commands save local selection in the temporary copy and execute no skill
content. They do not qualify client discovery or invocation. Apply and verify
also work in the temporary copy. The [runnable skills example](../../../../examples/skills/README.md)
and qualification procedures use a simpler skill and explain publication and
retained outputs.
