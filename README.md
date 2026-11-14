# ![OpenLune](assets/wordmark-readme.svg)

**Your AI development environment, managed as code.**

OpenLune brings your project's instructions, agents, skills, and MCP servers together in one setup. Define what your project needs in a shared manifest, and OpenLune configures your AI client, installs MCP servers and runtimes, and runs initialization steps.

Developers get a working AI setup without piecing it together by hand. Maintainers have one place to manage it and review changes.

The shared setup works across supported AI clients, so your team can collaborate without everyone using the same one. OpenLune preserves native features and makes compatibility limits clear.

Managed provisioning is implemented for macOS arm64 and Linux amd64. Linux
runtime checks passed on Debian 12 under Rosetta amd64 emulation; see the
[host compatibility record](internal/provision/testdata/qualification/increment9/README.md).
Windows amd64 implementation is available, with native runtime and client
qualification still pending; see the
[Windows record](internal/provision/testdata/qualification/windows/README.md).

## Terminal output

Plan and apply show the development environment: project instructions, named
agents, skills, tool access and MCP preparation. Verify checks the declared configuration
and prerequisites offline. Add `--details` to any of these commands for full file
diffs, native mappings, installation metadata and compatibility disclosures. Configuration
checks do not establish actual client discovery or runtime behavior.

Apply reports dependency preparation progress on stderr; bars count completed
recipes or environments, not download percentages. Redirected output uses the same
environment overview in plain text without animation.

Use `--plain` to disable styling and animation, or `--color auto|always|never` to
control color for `plan`, `apply` and `verify`. Automatic color respects any nonempty
`NO_COLOR` value. Explicit `--color always` overrides it; `--plain` takes precedence.
Resource names are emphasized, with restrained colors for changes and preparation
status. Every status keeps an explicit label in plain output. MCP launch stdout
remains unchanged for protocol traffic.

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

Choose your AI client and preview the development environment:

```sh
openlune plan --client copilot-cli
```

The default view shows project instructions, named agents, their settings and tool
access, and MCP preparation. Resources are marked add, update or unchanged. Use
`openlune plan --details` to inspect generated file diffs, native mappings and
compatibility limits. `--details` also works with apply and verify; `--plain`
controls styling and animation independently.

Apply installs the declared tools and generates the selected client’s configuration.
Use a durably installed or built OpenLune executable because native MCP entries
refer to its absolute path:

```sh
openlune apply
```

What this example does:

- The `instructions` section provides project-wide context and conventions. OpenLune generates the selected client's instruction file, such as `CLAUDE.md` or `.github/copilot-instructions.md`.

- The `reviewer` agent uses a single Markdown prompt across supported clients. Its capabilities allow reading and searching files, which OpenLune maps to client-specific tools. OpenLune rejects unsupported capability requirements before changing the setup.

- The `codegraph` entry declares Node and an npm package independently. Mise resolves and installs them. Your AI client launches the server through saved OpenLune state. Use optional `initialize` settings for indexing or other setup needed before tool queries, using the command documented by the server.

- The explicit `tools` list targets Copilot. Omit it for Claude to expose all server tools. OpenLune rejects an explicit list for Claude rather than silently exposing more tools. Client trust and approval settings still apply.

- All source paths are relative to the manifest: project guidance lives in `openlune/instructions.md`, and the reviewer's instructions live in `openlune/agents/reviewer.md`.

Commit the manifest and sources. Keep `.openlune/` and generated outputs local:
a fresh checkout cannot adopt existing native entries. Apply reviews the declared
runtimes, package versions and commands, then lets mise resolve and install them.
There is no dependency lock or lock-review step. Unchanged valid installations
are reused; fresh checkouts may resolve different transitive dependencies.
Changing only a server command, arguments or environment does not reinstall
unchanged tools. Default review shows changed launch settings even when tools are
already installed. Failed mise acquisition can be retried with ordinary apply.
Failures after package execution begins keep possible effects and name the
installation directory for inspection. See [ARCHITECTURE.md](ARCHITECTURE.md#installation-and-launch)
for storage, ownership, launch and repair limits.

Older `openlune.lock` files are ignored and left untouched. Existing installations
from the locked workflow require explicit repair before reuse; follow the
[legacy installation guidance](ARCHITECTURE.md#review-and-publication). Keep
ownership and initializer attempts when repairing local state.
