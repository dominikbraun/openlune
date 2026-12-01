# ![OpenLune](assets/wordmark-readme.svg)

**AI development environments as code.**

Declare your instructions, agents, skills, and MCP servers in one manifest. OpenLune sets them up in the AI client of your choice. It replaces duplicated definitions for each client, custom setup scripts, and manual onboarding steps.

**Supported clients:** Claude Code · Copilot · Grok Build · Codex · Antigravity

## Features

- **Shared manifest:** One declarative file defines your AI setup, and developers apply it to their preferred client.
- **MCP provisioning:** OpenLune installs MCP servers and their runtimes, and configures your client to use them.
- **Secrets management:** Credentials stay in your OS credential store, never in the manifest or generated config.
- **Portable agents:** Declare capabilities once, with client-specific models and reasoning effort where needed.
- **Reviewable changes:** See what will be installed and configured. None of it happens without your approval.

![OpenLune CLI Demo](assets/demo.gif)

## Example

Define your setup in `openlune/manifest.yaml` inside your project.

```yaml
version: "0.1"

instructions:
  project:
    source: instructions.md

agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    capabilities: [files.read, files.find, files.search]

skills:
  release-notes:
    source: skills/release-notes

mcp:
  codegraph:
    transport: stdio
    command: codegraph
    args: [serve, --mcp]
    install:
      tools:
        - tool: node
          version: "24.22.3"
        - tool: npm:@colbymchenry/codegraph
          version: "1.6.0"
    initialize:
      command: codegraph
      args: [init, --yes]
```

Choose your AI client and preview the development environment:

```bash
openlune plan --client copilot
```

Review the plan, then apply it.

```bash
openlune apply
```

Once you confirm, OpenLune will
- generate vendor-specific instructions like `CLAUDE.md` or `copilot-instructions.md`,
- create agent definitions with vendor-specific tool permissions,
- create custom skills,
- download and install the MCP servers and their runtimes,
- and configure your AI client to use these MCP servers.

## Installation

On **macOS** and **Linux**, run:

```bash
curl -fsSL https://openlune.io/install.sh | bash
```

On **Windows**, run:

```powershell
irm https://openlune.io/install.ps1 | iex
```

Alternatively, download a [binary from GitHub](https://github.com/dominikbraun/openlune/releases) and install it yourself.

## Documentation

Find the full OpenLune documentation at [openlune.io/docs](https://openlune.io/docs).
