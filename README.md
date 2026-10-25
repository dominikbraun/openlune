![Apolune](apolune-readme.svg)

# Apolune

> Agent Infrastructure as Code. Declare your agents, skills, MCP servers, and automations. Apply them to your preferred AI provider.

Agent environments are often assembled manually, leaving people on the same project with different configurations and workflows. Changes go untracked, and setups are hard to reproduce. Configuration is scattered across provider-specific files, project settings, onboarding instructions, and desktop applications – making it hard to see, review, and share the complete setup.

Apolune uses **Agent Infrastructure as Code** to manage reproducible, reviewable, and shareable AI development environments.

## Features

- **Declaration-First:** The versioned Apolune manifest acts as a single source of truth. A look into a project's manifest will give you the full picture of its AI development environment.

- **Configuration Management:** Apolune configures your AI provider, tracks configuration changes, and detects drift. Review updates before applying them and reproduce your setup across machines.

- **Runtime Management:** Automatically provision the MCP servers and automations your environment depends on, with visibility into their lifecycle and status. No manual management needed.

- **Native Capabilities:** Provider-specific instructions and features won't get lost. Apolune provides a consistent configuration language across providers, but keeps native semantics explicit.

- **Execution Policies:** Declare models, reasoning effort, and task-specific settings where providers support them. Make team execution policies and cost choices explicit, even when using different AI providers.
