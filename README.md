# ![OpenLune](assets/wordmark-readme.svg)

**Your AI development environment, managed as code.**

OpenLune brings your project's instructions, agents, skills, and MCP servers together in one setup. Define what your project needs in a shared manifest, and OpenLune configures your AI client, installs MCP servers and runtimes, and runs initialization steps.

Developers get a working AI setup without piecing it together by hand. Maintainers have one place to manage it and review changes.

The shared setup works across supported AI clients, so your team can collaborate without everyone using the same one. OpenLune preserves native features and makes compatibility limits clear.

## Implementation status

The CLI renders project instructions and agents for Copilot CLI and Claude Code.
It supports plan, apply and verify, checks ownership, and writes each file
atomically. A partially completed apply may need manual repair. Saved executable
plans and automatic recovery remain deferred.

Claude supports explicit model and effort settings; Copilot rejects them. Both
reject empty capability lists. Actual client discovery and execution have not
been verified. See the runnable [offline example](examples/offline/README.md) and
[project brief](PROJECT_BRIEF.md).

To try the built CLI on a small project in a temporary directory, follow the
[manual test walkthrough](testdata/manual/README.md).

Internal services can download and verify mise, install locked tools and launch
them on macOS arm64. Users supply tool identifiers, version requests and launch
settings. Mise manages runtimes and packages. Real checks cover Node, Python and
CodeGraph together, plus native jq, including unchanged reuse. See the
[qualification evidence](internal/provision/testdata/qualification/README.md).

The CLI and native MCP files do not use these services yet. Skills, MCP provisioning
from the manifest, and initialization in the example below remain unimplemented.
The current loader rejects those declarations.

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
      package: npm:@colbymchenry/codegraph
      version: "1.6.0"
    initialize:
      command: codegraph
      args: [init, --local-only]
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

In the intended workflow, applying the manifest will install the MCP servers and
generate client-specific configuration:

```sh
openlune apply
```

What this example is intended to do:

- The `instructions` section provides project-wide context and conventions. OpenLune generates the selected client's instruction file, such as `CLAUDE.md` or `.github/copilot-instructions.md`.

- The `reviewer` agent uses a single Markdown prompt across supported clients. Its capabilities allow reading and searching files, which OpenLune maps to client-specific tools. OpenLune rejects unsupported capability requirements before changing the setup.

- The `codegraph` entry declares an MCP server installed through npm. During provisioning, OpenLune automatically downloads its runtime and installs the package, then initializes the server. Your AI client launches it when needed.

- All source paths are relative to the manifest: project guidance lives in `openlune/instructions.md`, and the reviewer's instructions live in `openlune/agents/reviewer.md`.
