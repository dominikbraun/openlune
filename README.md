# ![OpenLune](assets/wordmark-readme.svg)

**Your AI development environment, managed as code.**

OpenLune brings your project's instructions, agents, skills, and MCP servers together in one setup. Define what your project needs in a shared manifest, and OpenLune configures your AI client, installs MCP servers and runtimes, and runs initialization steps.

Developers get a working AI setup without piecing it together by hand. Maintainers have one place to manage it and review changes.

The shared setup works across supported AI clients, so your team can collaborate without everyone using the same one. OpenLune preserves native features and makes compatibility limits clear.

## Implementation status

The CLI renders project instructions, agents and stdio MCP entries for Copilot CLI
and Claude Code. It supports offline plan/verify, reviewed apply, whole-file and
JSON entry ownership, and atomic publication of each file. A partially completed
apply may need manual repair. Saved executable plans and automatic recovery remain
deferred.

Apply can resolve and install declared MCP tools through managed mise on macOS
arm64. Declare every package/runtime requirement as data; mise interprets tool
identifiers and versions. OpenLune saves shared locks and local launch state, and
the AI client starts the server through OpenLune without resolving or downloading.
Unchanged valid apply installs and writes nothing. Launch and reuse check saved
metadata, installation roots and executable paths. They do not audit installed
file contents; changes to package files can go undetected.

Copilot supports explicit MCP server exposure. Claude rejects explicit exposure
because its native MCP format has no supported equivalent. This does not grant
agents access to MCP tools. Claude supports explicit model/effort settings for
agents; Copilot rejects them. Both reject empty agent capability lists.

A real Copilot CLI 1.0.83/Python smoke check on macOS arm64 covered discovery,
managed launch, explicit tool exposure and unchanged repeat apply using a local
model stub. It made no paid model call. Claude MCP runtime, instructions and agent
runtime behavior remain unqualified. See the
[3c evidence](internal/cli/testdata/qualification/README.md),
[provisioning evidence](internal/provision/testdata/qualification/README.md),
[offline example](examples/offline/README.md) and [project brief](PROJECT_BRIEF.md).
Initialization is not yet available through the CLI. Skills, HTTP MCP and agent
MCP references remain unimplemented.

Apply can target different clients in the same checkout. Their private outputs
coexist. A shared managed file or JSON entry is tracked once and can be updated
only when every client using it agrees on its contents. Existing unmanaged files
still block apply. Shared-output checks use each client's last-applied manifest
path. Client removal and automatic cleanup remain deferred.

Copilot and Claude render different MCP entry formats, so using the same native
server name in `.mcp.json` conflicts. Use distinct names in separate manifests
when applying MCP configuration for both clients.

To try the built CLI in a temporary directory, follow the
[manual test walkthrough](testdata/manual/README.md).

## Terminal output

Plan and apply show grouped review details, full changed-line diffs and a change
summary. Apply reports MCP resolution and installation progress on stderr; bars
count completed recipes or environments, not download percentages. Redirected
output uses plain text without animation.

Use `--plain` to disable styling and animation, or `--color auto|always|never` to
control color for `plan`, `apply` and `verify`. Automatic color respects any nonempty
`NO_COLOR` value. Explicit `--color always` overrides it; `--plain` takes precedence.
MCP launch stdout remains unchanged for protocol traffic.

## Features

- **One shared environment definition:** Define project instructions, agents, skills, and MCP servers in one shared, version-controlled manifest.

- **Reproducible onboarding and updates:** Repeat the declared setup across machines, preview changes before applying them, and detect configuration drift.

- **Dependencies included:** Automatically install MCP servers and their runtimes, run initialization steps, and configure your AI client to launch the servers.

- **Client choice with native features:** Apply the manifest to your preferred AI client, preserve native capabilities, and see where compatibility limits apply.

- **Explicit execution settings:** Declare models, reasoning effort, and tool permissions where needed. Make execution policies and cost choices visible.

## Example

Define your AI development environment in `openlune/manifest.yaml`. Contributors apply the manifest to their preferred AI client.

```yaml
version: "0.1"

instructions:
  source: instructions.md

agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    capabilities:
      - files.read
      - files.find
      - files.search

mcp:
  codegraph:
    install:
      tools:
        - tool: node
          version: "24.22.3"
        - tool: npm:@colbymchenry/codegraph
          version: "1.6.0"
    env:
      CODEGRAPH_NO_DOWNLOAD: "1"
    transport: stdio
    command: codegraph
    args: [serve, --mcp]
    tools:
      - codegraph_explore
```

Choose your AI client and preview the configuration changes:

```sh
openlune plan --client copilot-cli
```

Apply installs the locked tools and generates the selected client’s configuration.
Use a durably installed or built OpenLune executable because native MCP entries
refer to its absolute path:

```sh
openlune apply
```

What this example does:

- The `instructions` section provides project-wide context and conventions. OpenLune generates the selected client's instruction file, such as `CLAUDE.md` or `.github/copilot-instructions.md`.

- The `reviewer` agent uses a single Markdown prompt across supported clients. Its capabilities allow reading and searching files, which OpenLune maps to client-specific tools. OpenLune rejects unsupported capability requirements before changing the setup.

- The `codegraph` entry declares Node and an npm package independently. Mise resolves and installs them. Your AI client launches the server through saved OpenLune state. Initialization is not implemented; indexing or other setup needed for tool queries must be performed separately.

- The explicit `tools` list targets Copilot. Omit it for Claude to expose all server tools. OpenLune rejects an explicit list for Claude rather than silently exposing more tools. Client trust and approval settings still apply.

- All source paths are relative to the manifest: project guidance lives in `openlune/instructions.md`, and the reviewer's instructions live in `openlune/agents/reviewer.md`.

Commit the manifest, sources and `openlune/openlune.lock`. Keep `.openlune/` and
generated outputs local: a fresh checkout cannot adopt existing native entries.
The first apply reviews unresolved requirements, resolves them, then reviews the
concrete locks before installing. `--yes` approves both reviews. Package and backend
effects are kept on failure. See [ARCHITECTURE.md](ARCHITECTURE.md#mcp-workflow--current)
for storage, ownership, launch and repair limits.
