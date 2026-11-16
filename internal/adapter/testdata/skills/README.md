# Skill rendering checks

`source/` is a loader fixture with two skills, independent resource IDs and native
names, folded YAML, source comments, CRLF metadata, an executable script, a binary
asset and supporting Markdown. Native directories use resource IDs. Tests compare
every rendered byte and owner-execute requirement with the loaded source.
Compiling never writes files or runs the script or dynamic-context command.

The [Copilot skills reference](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#skills-reference)
defines metadata and project locations. The
[skill guide](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-skills)
describes supporting files. The
[Claude skills reference](https://code.claude.com/docs/en/skills)
defines native names, directory aliases, reserved locations, invocation defaults,
supporting files and client content expansion.
The [Codex skill guide](https://learn.chatgpt.com/docs/build-skills) defines
repository discovery under `.agents/skills`, native metadata, supporting files
and inherited invocation behavior. Codex CLI/Desktop runtime discovery and
invocation remain unverified.

[Gemini CLI skills](https://geminicli.com/docs/cli/skills/) use
`.gemini/skills` with a higher-precedence `.agents/skills` alias. Its
[loader](https://github.com/google-gemini/gemini-cli/blob/main/packages/core/src/skills/skillLoader.ts)
sanitizes invocation names; its
[manager](https://github.com/google-gemini/gemini-cli/blob/main/packages/core/src/skills/skillManager.ts)
looks them up without case sensitivity. Renderer tests preserve source bytes and
reject resulting invocation collisions. [Cursor skills](https://cursor.com/docs/skills)
use `.cursor/skills`, require the name to match the containing directory and
discover nested `SKILL.md` files recursively. Cursor also loads compatible skill
locations belonging to other clients. These interface checks do not establish
runtime discovery in either application.

Tests cover client limits and exact path/command collisions separately from
invalid loader declarations. They preserve valid broader names, long Claude
descriptions, native content and binary files. They do not prove discovery
isolation. Application and CLI tests cover publication, permission-aware
ownership, retention and rollback.
The separate [qualification record](qualification/README.md) covers the actual
Copilot CLI smoke run and its runtime limits.

To inspect the CLI preview from the repository root, build the executable and copy
the source fixture to a temporary directory:

```sh
go build -o /tmp/openlune ./cmd/openlune
skill_preview_root=$(mktemp -d)
cp -R internal/adapter/testdata/skills/source/. "$skill_preview_root/"
/tmp/openlune plan -C "$skill_preview_root" --client copilot --details
/tmp/openlune plan -C "$skill_preview_root" --client claude-code --details
```

These commands save local selection in the temporary copy and execute no skill
content. They do not qualify client discovery or invocation. Apply and verify
also work in the temporary copy. The [runnable example](../../../../example/README.md#local-skills)
and qualification procedures use a simpler skill and explain publication and
retained outputs.
