# OpenLune website implementation plan

Status: planned, not implemented. Prepared on 2026-11-12.

Build a custom Astro homepage and Starlight user documentation for `openlune.io`.
This document sequences the work for a later implementation session. Product
direction belongs in [PROJECT_BRIEF.md](PROJECT_BRIEF.md#website-and-user-documentation--planned);
technical choices belong in
[ARCHITECTURE.md](ARCHITECTURE.md#website-and-documentation--planned).

## Scope and decisions

- Agreed direction: one repository, one static website, a custom homepage at `/`,
  and lightly styled Starlight documentation at `/docs/`.
- Planned build: an independent npm project in `docs/`, using Markdown by default.
  No CLI changes are required to build or serve the website.
- Proposed hosting: GitHub Pages through GitHub Actions, subject to the checks
  below. Hosting access and domain ownership have not been verified.
- Deferred: multiple documentation versions, translations, a blog, interactive
  manifest editors, analytics, and a CMS. No custom search service is needed.

Implement the following slices in order. Keep each reviewable and record its
validation. A working local site does not depend on DNS or hosting access.

## 1. Confirm the baseline

- Read AGENTS.md, the brief, architecture, current CLI help, runnable examples and
  qualification evidence. Check current code and tests where documentation and
  implementation disagree. CLI work was in progress when this plan was written;
  do not freeze today's feature status into future public documentation.
- Determine which ref the first published docs describe. Before a release, label
  them as development documentation and explain that users must build that ref.
  Once a release exists, show its version and review installation instructions
  against its actual artifacts.
- Confirm the repository's default branch and GitHub Pages availability. Do not
  assume the branch is `main`.
- Inspect existing hosting and DNS for `openlune.io`, including any `www` records.
  Identify who can configure Pages and DNS. Existing services must be accounted
  for before changing records. This is a publication prerequisite, not a blocker
  for local implementation.

Completion: record the content baseline, proposed publication ref, hosting
availability and unresolved external setup in this plan.

## 2. Scaffold the static site

- Use the official Starlight starter in `docs/`. Select compatible stable Astro
  and Starlight versions and a supported Node version at implementation time.
  Commit the npm lockfile and document the Node version used locally and in CI.
- Use the starter's supported content configuration and schema. Retain only
  dependencies needed for the initial site. Remove starter example pages.
- Create `src/pages/index.astro` and place documentation under
  `src/content/docs/docs/`. Avoid a root Starlight content page that conflicts
  with the custom homepage. Do not set `base: '/docs'`: the same build serves `/`.
- Set the canonical site URL to `https://openlune.io`. Establish a consistent
  trailing-slash convention, internal links and a useful static 404 page.
- Provide npm scripts for development, Astro checks, build, production preview
  and internal-link verification. Use an established checker for generated HTML
  links and anchors rather than writing a general link-checking framework.
- Ignore `docs/node_modules/`, `docs/dist/` and generated Astro state. Add a
  `docs/README.md` covering setup, commands, page locations and publication.

Expected layout, with generated configuration details chosen by the starter:

```text
docs/
  README.md
  package.json
  package-lock.json
  astro.config.mjs
  public/
    CNAME                         # Add when GitHub Pages hosting is confirmed
  src/
    content.config.ts
    pages/
      index.astro                 # /
      404.astro
    content/docs/docs/
      index.md                    # /docs/
      getting-started.md
      guides/
      reference/
    styles/
      custom.css
.github/workflows/
  website.yml
```

Completion: a clean `npm ci`, checks and production build succeed. Serve the
production output and open `/`, `/docs/` and a nested documentation page directly.
No Go build or contributor configuration is needed to build the website.

## 3. Build the homepage and documentation shell

- Give the homepage a concise product explanation, one valid manifest example,
  links to getting started and GitHub, and a visible current-status statement.
  Separate future product direction from what the example actually does.
- Reuse `assets/wordmark.svg` and `assets/icon.svg` through supported Astro asset
  handling. If public files need copies, generate them from the masters during
  the build. Preserve the artwork on light and dark surfaces.
- Share brand colors and typography between the homepage and docs. Keep custom
  CSS small. Prefer a system font stack and Starlight's built-in components.
- Configure a deliberate sidebar, page contents, search, theme controls and
  repository/edit links. Use the actual branch and nested source paths for edit
  links. Verify that the header home link reaches `/` and docs links reach `/docs/`.
- Add descriptive page titles, descriptions, canonical URLs and a sitemap.
  Keep focus indicators, readable contrast and reduced-motion preferences.

Completion: inspect homepage and docs at mobile and desktop widths, in light
and dark themes. Check keyboard navigation, mobile navigation, code overflow and
logo rendering. Check search against a production build; dev-server behavior is
not sufficient evidence that the built search index works.

## 4. Write the initial documentation

Use these routes as the initial content outline. Adjust filenames consistently
if implementation reveals a clearer structure.

| Route | Required content |
| --- | --- |
| `/docs/` | What OpenLune does, current status, where to start, and version/ref covered. |
| `/docs/getting-started/` | Available installation method, prerequisites, small valid setup, plan → apply → verify. |
| `/docs/guides/shared-setup/` | Instructions and agents, source paths, client selection and overrides. |
| `/docs/guides/updating/` | Reapplying changes, ownership, local edits, retained resources and manual repair. |
| `/docs/reference/cli/` | Actual commands, flags, interactivity and important side effects. |
| `/docs/reference/manifest/` | Accepted fields, defaults, omitted versus empty values, paths and validation. |
| `/docs/reference/clients/` | Capability mappings, settings, generated paths, tested versions and runtime limits. |
| `/docs/troubleshooting/` | Conflicts, missing/edited files, invalid state and actionable recovery guidance. |

- Exercise the getting-started walkthrough with a built CLI in a temporary
  repository. Use an available source-build path if release installation is not
  available. Do not invent download URLs or package-manager installation methods.
- Base examples on runnable fixtures. Prefer linking to or including canonical
  example files using supported build interfaces over maintaining several copies.
- Audit MCP and provisioning status when writing. Add a focused guide if that
  workflow ships by then. Do not publish the README's intended schema as an
  accepted schema without checking implementation and tests.
- Explain what plan/apply/verify check and what they do not establish about actual
  AI-client behavior. Link compatibility claims to version-attributed evidence.
- Keep contributor design rationale in the brief and architecture. Public docs
  should explain observable behavior and user decisions.
- Update the repository README with public docs links once those URLs are live.
  Retain a useful GitHub introduction and runnable example.

Completion: the walkthrough succeeds, all documented flags/fields match the
chosen baseline, and planned features cannot be mistaken for shipped behavior.

## 5. Add CI validation and prepare deployment

- Create a workflow that installs the pinned Node version, runs `npm ci` within
  `docs/`, checks the site, builds it and checks generated internal links/anchors.
  Cache npm downloads using `docs/package-lock.json`.
- Validate pull requests without deployment credentials. Keep deployment in a
  separate job restricted to the confirmed publication ref or a deliberate manual
  dispatch of that ref. Publish the checked `docs/dist/` artifact without rebuilding.
- Use the supported GitHub Pages actions and environment. Grant Pages write and
  identity-token permissions only to deployment. Serialize production deployments.
- Ensure workflow triggers cover website sources, shared artwork and the workflow
  itself. Ensure required checks do not stay pending because of path filters.
- Choose the publication policy explicitly: during development, default-branch
  publication is reasonable with a development label. After releases begin,
  publish docs matching the release unless unreleased changes are clearly marked.
- Keep CI link checks local to the output. External-link availability can be
  checked separately without making routine builds depend on third-party uptime.

Completion: a pull request runs validation without publishing. A failed check
prevents deployment. The reviewed production artifact is ready for domain setup.

## 6. Publish and verify

- Confirm Pages hosting before adding `docs/public/CNAME` with `openlune.io`.
  Configure the custom domain and any required ownership verification in GitHub.
  Use GitHub's current documented DNS values rather than copying stale addresses.
- Enable Pages with GitHub Actions as its source. Configure the production
  environment and the publication ref restrictions.
- Change DNS after checking existing records and preserving unrelated services.
  Configure HTTPS and choose a consistent redirect for `www` if it is used.
- Check the public homepage, docs entry point, nested direct links, assets,
  canonical URLs, sitemap, 404 page, search and HTTPS after deployment.
- Document how to redeploy a prior successful source revision and verify its
  artifact. Do not rely on a force-push or changing DNS to recover a bad site build.
- Add live documentation links to the README and repository website metadata.
  Record the actual deployment and remaining limits in the brief and architecture.

Completion: the website is reachable at the intended domain, the documented
walkthrough matches its stated version/ref, and maintainers can reproduce the
build and redeploy it.

## Starting the implementation later

Begin with slices 1 and 2. Then implement the homepage/shell and initial content,
followed by CI and publication. Do not change DNS or publish while merely executing
this planning task. No website dependencies or workflows have been added yet.

Consult the current official instructions when implementing:

- [Starlight setup](https://starlight.astro.build/getting-started/)
- [Starlight pages and routing](https://starlight.astro.build/guides/pages/)
- [Astro deployment to GitHub Pages](https://docs.astro.build/en/guides/deploy/github/)
