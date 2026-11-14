# Initialization qualification

Checked on macOS arm64 with Git 2.49.0 on 2026-11-12. The external Git
initializer passed fresh apply, unchanged reuse, reuse across both clients,
verify, failed-attempt preservation and explicit retry. No AI client or MCP
connection was exercised.

From the repository root, with Go, Python 3 and Git installed:

```sh
go build -o /tmp/openlune ./cmd/openlune
python3 internal/initialization/testdata/qualification/run.py /tmp/openlune
```

The script runs Git in temporary repositories with an empty home, asserts the
outcomes and prints results. It needs no network or contributor configuration.

Current managed initialization checks and their replay script are documented in
[provisioning qualification](../../../provision/testdata/qualification/README.md).
The superseded dependency-lock workflow is retained in Git history.
