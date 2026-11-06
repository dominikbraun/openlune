![Apolune](apolune-readme.svg)

# Apolune

AI development environments are often assembled manually, leaving people on the same project with different configurations and workflows. Configuration is scattered across provider-specific files, local settings, onboarding instructions, and desktop applications – making it difficult to inspect, share, and reproduce the complete setup.

**Apolune makes AI development infrastructure declarative, reproducible, and manageable as code.**

## Features

- **Declaration-First:** Define agents, skills, MCP servers, and automations in a version-controlled manifest. Describe how your AI development environment should look, and Apolune makes sure it's set up properly.

- **Configuration Lifecycle:** Apolune configures your AI providers, tracks changes, and detects drift. Preview updates before applying them and reproduce your setup across machines.

- **Runtime Management:** Automatically provision your MCP servers and automations. Whether an MCP server requires Node.js, Python, or another runtime, Apolune handles the installation and configuration.

- **Native Capabilities:** Provider-specific features and instructions won't get lost. Apolune offers a consistent configuration model across AI providers, but also supports native capabilities.

- **Execution Policies:** Declare models, reasoning effort, and tool permissions where providers support them. Apolune makes execution policies and cost choices explicit, even when using different AI providers.

## Example

Define your AI development environment in `apolune/manifest.yaml`. Contributors apply the manifest to their preferred AI provider.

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

- The `instructions` section provides project-wide context and conventions. Apolune generates the selected provider's instruction file, such as `CLAUDE.md` or `.github/copilot-instructions.md`.

- The `reviewer` agent uses a single Markdown prompt across supported providers. Its capabilities allow reading and searching files, which Apolune maps to provider-specific tools. If a provider can't satisfy the declared capabilities, the execution fails.

- The `codegraph` entry declares an MCP server installed through npm. During provisioning, Apolune automatically downloads its runtime and installs the package, then initializes the server. Your AI client launches it when needed.

- All source paths are relative to the manifest: project guidance lives in `apolune/instructions.md`, and the reviewer's instructions live in `apolune/agents/reviewer.md`.

### Workflow

Choose your provider and preview the configuration changes:

```sh
apolune plan --provider copilot-cli
```

Then apply the manifest. This will provision the MCP servers and generate provider-specific configuration.

```sh
apolune apply
```
