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

Use `env` for literal settings and `envFrom` for launch-time credentials from your
OS credential store (`secret:NAME`) or the client's inherited environment
(`env:VARIABLE_NAME`). For example,
after installing the
[GitHub MCP server binary](https://github.com/github/github-mcp-server#build-from-source)
on your PATH:

```yaml
version: "0.1"
mcp:
  github:
    transport: stdio
    command: github-mcp-server
    args: [stdio]
    envFrom:
      GITHUB_PERSONAL_ACCESS_TOKEN:
        - "env:OPENLUNE_GITHUB_TOKEN"
        - "secret:github-token"
```

Onboard with the OS store:

```sh
openlune secret set github-token
openlune plan
openlune apply
openlune verify
```

For `secret set`, enter one line at the hidden terminal prompt; pressing Enter
alone stores an empty value. Repeat the
command to replace it, or use `openlune secret delete github-token` to remove it.
Do not pass values as arguments or pipe them into the command. Names are literal,
nonempty UTF-8 without control characters. The per-user `io.openlune.secrets`
namespace is shared across clients and checkouts. Rotations take effect on the
next server launch without applying configuration again.
The credential belongs to the OS user on the machine running `mcp run`; a remote
or container launch needs its own accessible store under that user.

OpenLune uses macOS Keychain through `/usr/bin/security`, Windows Credential
Manager, or Linux Secret Service. Linux needs a session D-Bus connection and an
available login collection, such as GNOME Keyring. The OS may request permission
or unlock through its own UI; unattended access depends on that OS setup.
OpenLune never falls back to a file store and never reads a credential prompt
from MCP stdin. Platform storage size limits apply. Offline checks and platform
builds do not prove native store access or desktop client behavior.

Alternatively, set `OPENLUNE_GITHUB_TOKEN` in the
environment that starts Copilot CLI or Claude Code; a shell export may not reach
a client started from a desktop app. Restart the client with an updated inherited
source value to rotate it.
OpenLune saves the reference, then reads it when `mcp run` starts the server.
Each target accepts one reference or a nonempty ordered list. A scalar and a
singleton list behave identically. Lists can contain multiple references of either
kind, with `secret:` or `env:` first. References are tried in order: the first present
value wins, including an explicitly empty value. Only an unset environment variable
or a credential reported as not found falls through. Credential store errors
(including unavailable or denied access) and invalid values abort launch immediately.
If every source is missing, the error names the server, target and attempted
references and explains how to set an inherited variable or use `openlune secret set`.
Changing references or their order requires apply but does not reinstall tools or
repeat initialization. Plan, apply and verify do not need the credential.
Resolved values are never written to generated configuration or OpenLune state.
A target cannot appear in both `env` and `envFrom`; managed environment restrictions
also apply to referenced targets. References affect only the server's child
environment, after executable selection. Initializers keep using literal `env`
overrides and the existing initialization environment; they do not receive
`envFrom` mappings. Only `envFrom` interprets the reference prefixes; an `env` value
such as `secret:foo` or `env:foo` stays literal. Source names are preserved exactly. No shell
expansion is performed.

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
HTTP headers and `envFrom` are unsupported; HTTP authentication remains client-owned.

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
