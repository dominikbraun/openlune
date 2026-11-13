# Local repository skills

This example declares one skill with Markdown guidance and an executable supporting
script. OpenLune publishes each file separately; it does not own the directory or
run the script during plan, apply or verify. The native name and resource ID happen
to match here, but they are independent settings.

From the OpenLune repository root, build the executable and copy the example:

```sh
go build -o /tmp/openlune ./cmd/openlune
skill_example_root=$(mktemp -d)
cp -R examples/skills/. "$skill_example_root/"
/tmp/openlune plan -C "$skill_example_root" --client copilot-cli --details
/tmp/openlune apply -C "$skill_example_root" --yes
/tmp/openlune verify -C "$skill_example_root"
/tmp/openlune apply -C "$skill_example_root" --yes
```

The last apply writes nothing. Copilot files appear under
`.github/skills/repository-notes/`. Repeat apply with `--client claude-code` to
publish `.claude/skills/repository-notes/` as well. Each client keeps separate
owned files. Copilot can also discover the Claude location; coexistence does not
guarantee discovery isolation.

Edit a source file to review an update. Change its owner-execute bit to review a
permission update. New files use 0644 or 0755. Updates preserve other existing
permissions and change only the owner-execute bit. The CLI's `--details` review
shows every source/output mapping, byte diff and requested mode.

Unrelated files in the native directory remain unmanaged. A declared file cannot
overwrite an unmanaged destination, even when its bytes match. Local byte or
owner-execute edits block apply and verify until restored or reviewed manually.

Removing a file or skill declaration retains its generated files and ownership.
Those files can remain discoverable or affect execution. Automatic deletion,
adoption, directory takeover and claim release are not implemented.

See the [qualification procedure and evidence](../../internal/adapter/testdata/skills/qualification/README.md)
for actual client discovery and invocation checks. OpenLune's verify command only
checks managed state; it does not execute either AI client.
