# ![OpenLune](assets/wordmark-readme.svg)

**Your AI development environment, managed as code.**

OpenLune brings your project's instructions, agents, skills, and MCP servers together in one setup. Define what your project needs in a shared manifest, and OpenLune configures your AI client, installs MCP servers and runtimes, and runs initialization steps.

Developers get a working AI setup without piecing it together by hand. Maintainers have one place to manage it and review changes.

The shared setup works across supported AI clients, so your team can collaborate without everyone using the same one. OpenLune preserves native features and makes compatibility limits clear.

## Implementation status

The CLI renders project instructions, agents, skills and stdio MCP entries for Copilot CLI
and Claude Code. It supports offline plan/verify, reviewed apply, whole-file and
JSON entry ownership, and atomic publication of each file. Returned publication
errors undo completed configuration writes when they remain
unchanged. Failed cleanup or abrupt termination may need manual repair. Saved
executable plans and crash recovery remain deferred.

Apply can resolve and install declared MCP tools through managed mise on macOS
arm64. Declare every package/runtime requirement as data; mise interprets tool
identifiers and versions. OpenLune saves local installation and launch state, and
the AI client starts the server through OpenLune without resolving or downloading.
Unchanged valid apply installs and writes nothing. Launch-only changes reuse the
same tools, and compatible OpenLune integration updates retain existing installations.
Launch and reuse check saved
metadata, installation roots and executable paths. They do not audit installed
file contents; changes to package files can go undetected.

Copilot supports explicit MCP server exposure. Claude rejects explicit exposure
because its native MCP format has no supported equivalent. This does not grant
agents access to MCP tools. Both clients render explicit model/effort settings for
agents and disclose native overrides and fallback. Copilot renders empty agent
capability and MCP exposure lists as `tools: []`; omission inherits tools. Claude rejects empty agent
capability lists. Copilot empty-list runtime behavior remains unqualified.

Agent names are separate from resource IDs and filenames. Copilot allows display
names such as `Security Auditor`; Claude applies its documented name constraints.
Agent files use resource IDs. Prompt text stays literal, including leading `---`.
Other clients' instruction files are disclosed during review and preserved.
See the [naming and source contracts](ARCHITECTURE.md#manifest-and-sources--current)
for client-specific rules and retained profiles from older generated filenames.

A real Copilot CLI 1.0.83/Python smoke check on macOS arm64 covered discovery,
managed launch, explicit tool exposure and unchanged repeat apply using a local
model stub. It made no paid model call. An isolated Claude Code 2.1.323 check
accepted the shared inherited-exposure format and connected to a fixture server;
full model-visible MCP behavior, instructions and agent runtime remain unqualified.
See the [shared MCP evidence](internal/adapter/testdata/mcp-shared/README.md),
[3c evidence](internal/cli/testdata/qualification/README.md),
[provisioning evidence](internal/provision/testdata/qualification/README.md),
[project example](examples/README.md) and [project brief](PROJECT_BRIEF.md).
Initialization is supported, with a separate
[external Git check](internal/initialization/testdata/qualification/README.md) and
[managed TypeScript check](internal/initialization/testdata/qualification/managed/README.md).
The [Python/HTTPie recipe](internal/provision/testdata/qualification/7b-python.md)
records historical pipx evidence and the former locked-workflow limitation.
The [normal-installation checks](internal/provision/testdata/qualification/7d-installation.md)
cover the workflow introduced in 7d.
Local skill declarations, `SKILL.md` metadata and source-tree loading are
implemented under the [skill contract](ARCHITECTURE.md#repository-skills--current).
Both adapters render skills for offline `plan` review, including supporting files
and executable intent. `apply` publishes separately owned skill files; `verify`
checks their bytes and owner-execute bits. Removed files stay retained and can
remain discoverable. See the [skills example](examples/skills/README.md) and
[qualification record](internal/adapter/testdata/skills/qualification/README.md):
Copilot CLI 1.0.83 passed discovery and body loading in an isolated local-stub
context; Claude runtime remains unqualified. HTTP MCP and agent MCP references
remain unimplemented.

Apply can target different clients in the same checkout. Their private outputs
coexist. A shared managed file or JSON entry is tracked once and can be updated
only when every client using it agrees on its contents. Existing unmanaged files
still block apply. Shared-output checks use each client's last-applied manifest
path. Client removal and automatic cleanup remain deferred.

Plan and apply remember the client and manifest path locally. After
`openlune plan --client copilot-cli --manifest config/manifest.yaml`, plain
`openlune apply` and `openlune verify` reuse both choices. Either flag overrides
its saved value; verify never changes the saved choices. Select
`--manifest openlune/manifest.yaml` on plan or apply to return to the default path.

Use `--directory <project>` or `-C <project>` after `plan`, `apply` or `verify`
to target another project. Relative directory paths start at your current
directory; absolute paths also work. The default manifest and any `--manifest`
path are relative to that target. Its saved choices, local state and generated
files stay there. Repeat the directory option on each invocation:

```sh
openlune plan -C ../my-project --client claude-code
openlune apply -C ../my-project
openlune verify -C ../my-project
```

A declaration with inherited MCP exposure can use the same manifest and native
server name for both clients. Both share one managed `.mcp.json` entry. Claude
still rejects explicit exposure lists. Previously generated entries with different
names remain retained; OpenLune does not automatically consolidate or delete them.

To try the built CLI in a temporary directory, follow the
[manual test walkthrough](testdata/manual/README.md).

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
installation directory for inspection. See [ARCHITECTURE.md](ARCHITECTURE.md#mcp-workflow--current)
for storage, ownership, launch and repair limits.

Older `openlune.lock` files are ignored and left untouched. Existing installations
from the locked workflow require explicit repair before reuse; follow the
[legacy installation guidance](ARCHITECTURE.md#legacy-installation-repair). Keep
ownership and initializer attempts when repairing local state.

## Initialization

Declare `mcp.<id>.initialize` with a required `command` and optional `args` and
literal `env`. Initialization runs directly from the repository root after
installation and before MCP launch bindings or native configuration
are published. It receives EOF input. The initializer can use a different command
from the server, within the same managed installation or external environment.
Plan and verify remain offline; client launch never initializes.

Successful unchanged initialization is reused across clients. Attempts live in
`.openlune/initialization/<id>.json`. Changed inputs after success require
`openlune apply --rerun-init <id>`; failed or interrupted attempts require
`openlune apply --retry-init <id>`. Repeat either option for different
server IDs. `--yes` does not replace these decisions. Use rerun explicitly when
repository contents change and initialization should run again: file contents
are not part of the reuse check. External reuse tracks declared environment
overrides and the selected executable, so changing terminal sessions alone does
not force rerun. Execution still inherits the full environment; request rerun when
inherited settings such as HOME or credentials matter to initialization. Apply
rechecks the full effective environment during review.

External command names use inherited PATH with server `env` overrides; initializer
`env` overrides apply afterward. Explicit paths such as `./scripts/server` resolve
against the project root, including with `-C`; absolute paths bypass PATH lookup.
Missing explicit paths never fall back to another command. Client launch uses
the saved absolute server executable. Older successful attempts upgrade without
execution when their original complete inputs match. When an old digest cannot
prove reuse after changes, explicit rerun is required.

The initial apply review authorizes declared initialization in the managed tool
environment. Expected command discovery does not ask for another approval.
Initializer overrides shadow server overrides for reuse, so changing a hidden
server value does not repeat initialization.
Failure keeps package and initializer effects and prevents new configuration
publication. Inspect those effects and perform any cleanup before retrying.

For a manual launch of an applied MCP server, use
`openlune mcp run -C ../my-project --server <resource-id>`.
This reads saved launch state, not the manifest. Each invocation connects one
server through stdin/stdout; the AI client normally starts each configured server
separately. Generated client entries continue to use `--root <absolute-root>`.
Do not combine `--root` with `--directory` or `-C`.
