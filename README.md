# ![OpenLune](assets/wordmark.svg)

**Your AI development environment, managed as code.**

OpenLune brings your project’s instructions, agents, skills, and MCP servers together in one version-controlled setup. Define what your project needs in a shared manifest, and OpenLune installs the packages and runtimes, runs initialization steps, and configures your AI client.

Teammates and contributors get a working AI setup without piecing it together by hand. Maintainers have one place to manage it, review changes, and preview updates before applying them.

The shared setup works across supported AI clients, so your team can work together without everyone using the same one. OpenLune preserves supported native features and makes compatibility limits clear.

## Features

- **One shared environment definition:** Define agents, skills, MCP servers, and automations in a version-controlled manifest. Describe how your AI development environment should look, and OpenLune makes sure it's set up properly.

- **Reproducible onboarding and updates:** OpenLune configures your AI providers, tracks changes, and detects drift. Preview updates before applying them and reproduce your setup across machines.

- **Dependencies included:** Automatically provision your MCP servers and automations. Whether an MCP server requires Node.js, Python, or another runtime, OpenLune handles the installation and configuration.

- **Client choice with native features:** Provider-specific features and instructions won't get lost. OpenLune offers a consistent configuration model across AI providers, but also supports native capabilities.

- **Explicit execution settings:** Declare models, reasoning effort, and tool permissions where providers support them. OpenLune makes execution policies and cost choices explicit, even when using different AI providers.

## Example

Define your AI development environment in `openlune/manifest.yaml`. Contributors apply the manifest to their preferred AI provider.

```yaml
version: "0.1"

instructions:
  source: instructions.md

agents:
  reviewer:
    instructions: agents/reviewer.md
    capabilities:
      - files.read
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

- The `instructions` section provides project-wide context and conventions. OpenLune generates the selected provider's instruction file, such as `CLAUDE.md` or `.github/copilot-instructions.md`.

- The `reviewer` agent uses a single Markdown prompt across supported providers. Its capabilities allow reading and searching files, which OpenLune maps to provider-specific tools. If a provider can't satisfy the declared capabilities, the execution fails.

- The `codegraph` entry declares an MCP server installed through npm. During provisioning, OpenLune automatically downloads its runtime and installs the package, then initializes the server. Your AI client launches it when needed.

- All source paths are relative to the manifest: project guidance lives in `openlune/instructions.md`, and the reviewer's instructions live in `openlune/agents/reviewer.md`.

### Workflow

Choose your provider and preview the configuration changes:

```sh
openlune plan --provider copilot-cli
```

Then apply the manifest. This will provision the MCP servers and generate provider-specific configuration.

```sh
openlune apply
```
