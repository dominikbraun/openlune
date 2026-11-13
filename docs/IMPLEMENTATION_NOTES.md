# Website foundation notes

Checked on 2026-11-13. This is a contributor record for steps 1 and 2 of
[WEBSITE_PLAN.md](../WEBSITE_PLAN.md), not public product documentation.
The root plan, brief and architecture were left unchanged because this task
permits changes only inside `docs/`.

## Content baseline and proposed publication ref

- The checkout started on `website-foundation` at
  `4a43a6bf001c1125d8dc3ed36c8fb6e3581e9efa` (`Simplify default CLI output (#2)`).
  It already contained uncommitted manifest/spec/adapter changes for skills.
  Those changes are outside this scaffold and were left untouched.
- Read `AGENTS.md`, `PROJECT_BRIEF.md`, `ARCHITECTURE.md`, the website plan,
  offline and MCP examples, the manual walkthrough and qualification records
  under `internal/{adapter,cli,initialization,mise,provision}/testdata/`.
- Built the working CLI into a temporary directory and inspected root, plan,
  apply, verify and MCP-run help. Ran plan, apply, verify and repeat apply against
  temporary copies of the offline example for both supported clients. All exited 0.
  No actual AI client, managed installer or initializer was run for this audit.
- The contracts describe the configuration, MCP and initialization workflows as
  implemented. They still describe skills as planned, while the working loader
  already accepts skills and the adapters report skill rendering as unimplemented.
  This is active work, not a settled public support claim.
- Instruction/agent runtime behavior remains unqualified. Recorded Copilot MCP
  evidence uses CLI 1.0.83 with managed Python 3.13.9 on macOS arm64 and a local
  model stub. Real provisioning/MCP runs predate the current version-4 launch
  records and reduced installed-file checks. External Git initialization has
  separate evidence; a real managed initializer remains unqualified. These
  records are evidence for their stated contexts, not blanket compatibility.
- The GitHub releases API returned no releases. No release artifacts or
  installation URLs have been assumed.
- **Proposal:** publish development documentation from `main` after content and
  deployment review. The initial documentation must name its reviewed commit and
  explain that users build that ref. A release should trigger a new content and
  artifact review. No public product content is included in this scaffold.

## Repository, hosting and domain checks

- GitHub reports `main` as the default branch for `dominikbraun/openlune`.
  The repository is private, `has_pages` is false, and the connected account has
  repository administration permission. The repository owner `dominikbraun` can
  arrange repository settings, subject to account eligibility.
- **Unresolved:** Pages eligibility for this private repository. GitHub requires
  a qualifying paid plan for private-repository Pages. The account plan was not
  exposed by the repository metadata; the connector does not support the Pages
  settings endpoint. `has_pages: false` establishes that Pages is not enabled,
  not whether it can be enabled. Confirm this in repository settings before CI
  deployment work. See [GitHub Pages availability](https://docs.github.com/en/pages/getting-started-with-github-pages/what-is-github-pages).
- Cloudflare reports an active `openlune.io` zone. The connected account has DNS
  read/edit permission. Its authoritative nameservers are
  `aaden.ns.cloudflare.com` and `mariah.ns.cloudflare.com`.
- The zone contains two DNS records: unproxied CNAMEs for `openlune.io` and
  `www.openlune.io`, both targeting `apolune-io.onrender.com`. Public apex queries
  resolve to `216.24.57.18` and `216.24.57.16` through flattened CNAME resolution.
  The zone listing returned no other records at audit time.
- HTTPS to the apex returned 200 with Render response headers. HTTPS to `www`
  returned 301 to `https://openlune.io/`. This is an existing live site, so a
  future Pages migration must account for it and preserve the intended redirect.
- **Unresolved:** identify the Render service administrator and agree how the
  existing site will be replaced. Recheck DNS, domain ownership verification,
  account eligibility and production-ref restrictions at publication time.
  No hosting settings or DNS records were changed. No CNAME file was added.

## Scaffold choices

- Generated `docs/` with the official Starlight starter using create-astro 5.3.1.
  Kept its supported `docsLoader()` / `docsSchema()` collection and strict
  TypeScript configuration; removed the sample content and starter artwork.
- Pinned Astro 7.4.11 and Starlight 0.42.11, the current registry stable tags.
  Starlight declares Astro `^7.2.10` compatibility. It is still a pre-1.0 project;
  no unreleased package or prerelease tag was selected.
- Pinned Node 24.22.3 LTS in `.node-version` for local use and future CI.
  Validation uses npm 11.6.2. The host's default Node 25.2.1 is EOL, so it was not
  used to validate the project. This adds no CLI runtime dependency.
- Added only Astro checks, compatible TypeScript 6 and Linkinator as development
  tooling. Astro owns its image dependency; there is no extra UI framework or
  standalone MDX integration.
- Static output uses `https://openlune.io`, no base prefix and trailing slashes
  on page URLs. The custom root and 404 pages coexist with Markdown under
  `src/content/docs/docs/`. The nested placeholder tests direct navigation and
  an anchor without claiming any product behavior.
- A static favicon endpoint imports the master icon as raw SVG and emits its
  bytes unchanged. There is no separate artwork copy or image-processing script.
- Linkinator checks generated HTML, internal assets and anchors against local
  output, including canonical-domain URLs. External availability is excluded.
  Styling, real content, deliberate navigation/search review, CI and publication
  remain later steps in the website plan.

## Validation

Validation results will be recorded after the clean install and production checks.
