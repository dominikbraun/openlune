![Apolune](apolune-readme.svg)

# Apolune

Agent environments are often assembled manually, leaving people on the same project with different configurations and workflows. Changes go untracked, and setups are hard to reproduce. Configuration is scattered across provider-specific files, project settings, onboarding instructions, and desktop applications – making it hard to see, review, and share the complete setup.

**Apolune makes AI development infrastructure declarative, reproducible, and manageable as code.**

## Features

- **Declaration-First:** Define agents, skills, MCP servers, automations, and provider settings in a version-controlled manifest. Describe how your AI development environment should look, and Apolune makes sure it's set up that way.

- **Configuration Lifecycle:** Apolune configures your AI providers, tracks configuration changes, and detects drift. Preview updates before applying them and reproduce your setup across machines.

- **Runtime Management:** Automatically provision your MCP servers and automations. Whether an MCP server requires Node.js, Python, or another runtime, Apolune handles the installation and configuration.

- **Native Capabilities:** Provider-specific features and instructions won't get lost. Apolune offers a consistent configuration model across AI providers, but also supports native capabilities.

- **Execution Policies:** Declare models, reasoning effort, and tool permissions where providers support them. Apolune makes execution policies and cost choices explicit, even when using different AI providers.
