# ![OpenLune](assets/wordmark-readme.svg)

**Your AI development environment, managed as code.**

Declare project instructions, agents, skills and MCP servers once. Contributors
choose Copilot CLI or Claude Code, review the setup and apply it. OpenLune writes
native configuration, installs declared tools and runs initialization; your AI
client owns discovery, permissions, authentication and server lifecycle.

Managed provisioning supports macOS arm64 and Linux amd64. Windows amd64 is
implemented but awaits native runtime and client qualification. See the
[qualification guide](internal/provision/testdata/qualification/README.md) for
tested environments and limits.

## Get started

Build from this checkout using the Go version declared in [go.mod](go.mod):

```sh
go build -o bin/openlune ./cmd/openlune
```

Put the binary on your PATH at a stable location. Generated stdio MCP entries
refer to its absolute path, so keep it available after applying.

In your project, create `openlune/manifest.yaml`:

```yaml
version: "0.1"

instructions:
  source: instructions.md

agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    capabilities: [files.read, files.find, files.search]
```

Add your guidance to `openlune/instructions.md` and the agent prompt to
`openlune/agents/reviewer.md`. Source paths are relative to the manifest directory;
OpenLune preserves their content literally.

```sh
openlune plan --client copilot-cli
openlune apply
openlune verify
```

Choose `claude-code` instead for Claude Code. Client and manifest choices are saved
locally; `--manifest` selects another manifest and `-C` targets another project.
Use `apply --yes` for noninteractive approval. Plan executes no packages; apply
reviews and prepares the setup; verify checks local configuration and prerequisites
without running the AI client.

Commit the manifest and sources. Keep `.openlune/` and generated client outputs
local and ignored: a fresh checkout cannot adopt existing native files. Apply
protects unmanaged files and local edits. Removed declarations currently retain
outputs, which may remain discoverable.

## Tools, skills and MCP

Portable capabilities map to native tools without granting unrequested
capabilities. Omission inherits defaults; an empty list requests no portable
tools. Client-specific settings can declare native tools, model and effort.
Native availability and permission checks remain with the client.

Local skills copy `SKILL.md` and supporting files into client discovery paths.
See [local skills in the example project](example/README.md#local-skills).

Stdio MCP servers declare a command, literal arguments/environment and optional
`install.tools` requirements. Mise resolves and installs those requirements;
OpenLune saves how the client should launch them. Optional `initialize` runs
setup before publishing configuration. See the complete
[example project](example/README.md) for runnable manifests and the MCP probe.

HTTP MCP servers connect directly from the AI client:

```yaml
version: "0.1"
mcp:
  atlassian:
    transport: http
    url: https://mcp.atlassian.com/v2/mcp
```

Apply writes the native `.mcp.json` entry without connecting or signing in. Open
Copilot CLI or Claude Code in the project and use `/mcp` to check connections;
complete project trust and browser sign-in when prompted. The client keeps its
credentials and manages reconnection. Successful apply does not start MCP servers,
and verify checks local configuration, not remote connectivity or authentication.
`mcp run`, installation and initialization apply only to local stdio processes.
HTTP headers and secret sourcing are not implemented yet.

Unchanged apply reuses valid installations without upgrading. Launch-only edits
do not reinstall tools. Fresh installations may resolve different transitive
dependencies; there is no dependency lock. Copilot supports explicit server tool
exposure lists. Claude supports all-tool exposure (omission or `["*"]`), but cannot
honor restricted lists. Server exposure and agent MCP access are separate.

Successful initialization is reused across clients. Use `--rerun-init <id>` for
intentional repetition or changed inputs, and `--retry-init <id>` after failure
or interruption. `--yes` alone never repeats those effects. Failed installation
or initialization can leave effects; follow the resource-specific diagnostic
and preserve ownership and attempt state during repair.

## Inspect and troubleshoot

Default output shows the environment and meaningful changes. Add `--details` to
plan, apply or verify for file diffs, native mappings and diagnostic metadata.
Use `--plain` to disable styling/animation, or `--color auto|always|never` for
color control. Automatic color respects `NO_COLOR`; `--plain` takes precedence.
These flags do not change execution or authorization.

For a local walkthrough, use the [example project](example/README.md) directly
or copy it to a temporary directory.
For development, read [AGENTS.md](AGENTS.md), the
[product brief](PROJECT_BRIEF.md) and relevant [architecture](ARCHITECTURE.md)
sections. Run the offline suite with `go test ./...`; runtime replay instructions
live in the qualification guides linked from the architecture.
