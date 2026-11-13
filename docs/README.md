# OpenLune website scaffold

This independent npm project implements the local setup from steps 1 and 2 and
the visual shell from step 3 of [the website plan](../WEBSITE_PLAN.md), plus the
validation portion of step 5. The homepage uses the project slogan.
Documentation pages contain placeholders only. Product examples, guides,
references and publication remain later work.

Website sources stay in `docs/`. The validation workflow lives in
`.github/workflows/website.yml`. The root plan, brief and architecture were left
unchanged during the earlier scaffold and visual work, which was restricted to
`docs/`.

## Setup and commands

Use Node **24.22.3** (LTS), pinned in `.nvmrc` and `package.json`. With nvm,
run these commands from this directory:

```sh
nvm install
nvm use
npm ci
npm run check
npm run build
npm run check:links
```

The scaffold uses Astro 7.4.11 and Starlight 0.42.11 from the official Starlight
starter, with its content loader, schema and strict TypeScript configuration.
The npm lockfile fixes the dependency tree. No Go build, AI client, contributor
configuration or environment secrets are required to build the website.

| Command | Purpose |
| --- | --- |
| `npm run dev` | Start the development server with live reload. |
| `npm run check` | Run Astro and TypeScript diagnostics. |
| `npm run build` | Generate the static site and Starlight search index in `dist/`. |
| `npm run preview` | Serve the production output locally. Run build first. |
| `npm run check:links` | Check generated HTML links, anchors and CSS asset references. Run build first. |
| `npm run astro -- <command>` | Run another Astro command. |

[Linkinator](https://github.com/JustinBeckwith/linkinator) starts its own temporary
local server and checks every generated HTML file, including pages without
incoming links. Its configuration skips URLs outside that local server, so the
check does not depend on external sites. Use root-relative internal links, such
as `/docs/`, with a trailing slash for page routes. Absolute production URLs in
metadata are skipped. Dynamically inserted links and anchors are not checked.

CI uses `node-version-file: docs/.nvmrc` with `actions/setup-node`, then runs
`npm ci`, check, build and check:links from `docs/`. Node 24.22.3 and npm 11.6.2
were used locally on macOS arm64. Deployment remains a separate planned step.

Rechecked on 2026-11-13: npm audit still reports three moderate advisories in
Linkinator's development-only `glob`/`minimatch` dependency chain
([glob advisory](https://github.com/advisories/GHSA-3g3m-2fjr-6pw4),
[minimatch advisory](https://github.com/advisories/GHSA-g3hv-75wg-m249)). They affect
glob traversal and pattern processing. This project passes a fixed local pattern;
these tools are not shipped in the static output. The latest Linkinator is still
8.1.0 and requires `glob: ^13.0.0`, within the affected dependency range. No forced
dependency downgrade or major override was applied. Recheck upstream fixes when
updating dependencies.

## Continuous integration

[The website workflow](../.github/workflows/website.yml) validates every pull
request, pushes to `main`, and manual dispatches. It has no path filters, so
changes to shared artwork and workflow configuration are covered and a required
website check will not remain pending when a pull request changes other files.
Branch protection is not configured by this workflow.

The `Validate website` job runs on `ubuntu-24.04` with the pinned Node version.
It caches npm downloads using `docs/package-lock.json`, installs with `npm ci`,
runs Astro checks, builds once and checks generated links and anchors locally.
External-link availability and npm audit are not separate required checks.
The known development dependency advisories are recorded above.

Only after every check succeeds, the workflow uploads that same `docs/dist/`
tree as `website-<commit SHA>`, retained for seven days. The artifact contains
the built files at its root, including hidden build outputs. A missing output
fails the upload. Download and extract it from the successful workflow run to
inspect the checked build; serve it with a static web server to use search and
direct routes. The artifact is not a hosted preview or a deployed website.

Actions are pinned to verified full commit IDs. The workflow grants only
`contents: read`, does not persist checkout credentials, and references no
repository secrets, Pages environment or deployment permissions. New runs cancel
older validation for the same event and pull request or branch. No DNS, Pages
settings or existing Render service is changed.

Local validation on 2026-11-13 passed actionlint 1.7.12 and the clean install,
Astro checks, build and link-check commands on Node 24.22.3. The action commit
IDs and inputs were checked against their official release tags and metadata.
The workflow has not run on GitHub yet; Linux runner execution and artifact
upload remain to be verified after these changes are committed and pushed.

## Page locations

| Source | Generated route |
| --- | --- |
| `src/pages/index.astro` | `/` — custom Astro placeholder homepage |
| `src/pages/404.astro` | `404.html` — static error page with recovery links |
| `src/content/docs/docs/index.md` | `/docs/` — Starlight placeholder |
| `src/content/docs/docs/scaffold.md` | `/docs/scaffold/` — nested layout preview with placeholder text |
| `src/pages/favicon.svg.ts` | `/favicon.svg` — emits the master `../assets/icon.svg` unchanged at build time |

The second `docs` directory creates the URL prefix. Do not add a Starlight
`src/content/docs/index.md` that would compete with the custom homepage.
`src/content.config.ts` retains the starter's supported `docsLoader` and
`docsSchema`. Starter example content, artwork and editor settings were removed.
The starter's direct Sharp dependency was removed because this scaffold does not
process raster images. Astro may still install it as a transitive dependency.

`astro.config.mjs` sets `site: 'https://openlune.io'`, static output and
`trailingSlash: 'always'`. It intentionally leaves `base` unset. The pages provide
language and viewport metadata, descriptive titles,
canonical URLs, a sitemap and a skip link. All pages carry `noindex` metadata;
revisit this before publishing real content. Starlight supplies the documentation
shell without a separate UI framework.

## Visual shell

See [the design notes](DESIGN.md) for the agreed visual direction and the reasons
behind the layout, navigation and interaction choices. The code owns exact values.

The homepage is a standalone Astro page: a centered wordmark, the slogan
"AI Development Environments as Code", and buttons linking to the documentation
and GitHub repository. It has no header or footer. The 404 route and documentation
use Starlight's supported layout. `Header.astro` composes Starlight's title,
search and social components without an additional Docs navigation item.

`SystemTheme.astro` applies the system light or dark preference before painting
and follows later system preference changes. The empty `ThemeSelect.astro`
override removes Starlight's desktop and mobile dropdowns. Previously saved
manual theme preferences are not read or changed.

`src/styles/custom.css` shares the system font stack, neutral gray palette,
focus indicators and reduced-motion rules across the site. Both the documentation
header and homepage import the master `../assets/wordmark.svg`. The artwork keeps
its original gradient. Astro emits the SVG unchanged with a hashed asset URL;
the favicon still emits the master icon. No separate artwork copies or external
fonts are maintained. Product examples and getting-started content remain deferred.

The sidebar uses direct, ungrouped links to the two existing placeholder pages. Mobile
navigation and Pagefind search remain enabled. The page contents navigation is
disabled on desktop and mobile. Edit links
target `main` with paths under `docs/src/content/docs/docs/`; Starlight appends the
source path relative to this npm project's root. The home and error pages are
excluded from search. Search currently covers the two placeholder pages.

After building, run `npm run preview` and open `/`, `/docs/` and
`/docs/scaffold/` directly. An unknown path should return the custom 404 page.
`node_modules/`, `dist/` and `.astro/` are ignored by this directory's `.gitignore`.

## Scaffold validation

On 2026-11-13, a clean `npm ci`, `npm run check`, `npm run build` and
`npm run check:links` passed on the pinned Node version. Astro check reported no
errors, warnings or hints. The build emits Starlight's warning about the absent
optional `i18n` collection; translations are outside this slice. Telemetry was
disabled during validation with `ASTRO_TELEMETRY_DISABLED=1` to avoid writing
personal Astro preferences.

The production preview served `/`, `/docs/` and `/docs/scaffold/` directly in the
browser. HTTP checks confirmed status 200, canonical URLs and `noindex` metadata.
An unknown route returned status 404 with the custom error page. The generated
favicon matched the master SVG byte for byte. Temporary generated fixtures
confirmed that link checks accept a valid cross-page anchor, skip an unreachable
external URL, and fail for both a missing page and a missing anchor. Those test
fixtures were removed.

The visual shell passed Astro checks, a production build and generated link
checks. Browser QA covered 320px and 390px mobile widths, an 820px tablet width
and a 1280px desktop width, with light and dark themes. Checks covered navigation,
theme continuity between pages, the mobile menu and Escape dismissal, visible
keyboard focus and skip-link flow. A temporary long-code page kept horizontal
scrolling inside the code block without widening the page; it was removed before
the final build. Production search returned both placeholder pages and opened a
nested result successfully. Metadata, sitemap contents, exact master SVG bytes
and the full edit-link paths were also checked.

The minimal homepage and neutral documentation shell were checked at 320px and
1280px widths. Checks covered button destinations, keyboard focus and skip links,
mobile navigation, absence of theme controls, and production search. Both palettes
were inspected, using temporary static light-theme fixtures because the test
browser follows a dark system preference. Those fixtures were removed. The theme
script was separately exercised with both initial preferences and subsequent
changes in either direction.

The quietest text colors have contrast ratios of 5.50:1 on the light background
and 7.85:1 on the dark background. Browser
QA used the in-app browser on macOS; other browser engines remain untested.

## Baseline and publication prerequisites

Checked on **2026-11-13**. These are contributor setup notes, not public product
documentation or a promise about future releases.

- Content audit baseline: commit `adf7310c6fc05aaf3af6026aae73d88705b1aea2`
  (`Simplify the default environment overview (#3)`), after fetching and
  fast-forwarding to the updated `origin/main`. Reviewed the brief, architecture, current
  CLI help, runnable examples, manifest validation and qualification evidence.
  A source build passed the offline example's plan → apply → verify → repeat
  apply for both clients, in temporary repositories with an isolated home.
- The repository's confirmed default branch is `main`. GitHub listed no releases.
  Proposed first publication ref: the reviewed `main` commit at publication time,
  described as development documentation. Pin its commit and explain how to build
  that ref when actual documentation is written. Recheck releases and artifacts
  then; this scaffold gives no installation instructions.
- Treat qualification as version- and context-specific. Existing evidence records
  separately cover provisioning, Copilot MCP and an external Git initializer.
  Some records describe earlier inventory-based launch checks; they explicitly
  say the current metadata-only checks have not been requalified. No client or
  package qualification was rerun for this website setup. Reaudit implementation
  and evidence when writing content rather than copying today's feature status.
- Repository admin access is confirmed through the connected GitHub account.
  The repository is currently private. Pages availability and enabled status are
  **unconfirmed**: the connector does not expose the Pages settings endpoint,
  and the account's qualifying plan has not been verified. GitHub documents
  [which plans support Pages for private repositories](https://docs.github.com/en/pages/getting-started-with-github-pages/what-is-github-pages).
- The existing `https://openlune.io/` responds with HTTP 200 and Render headers.
  Apex A records are `216.24.57.16` and `216.24.57.18`; no apex AAAA answer was
  returned. `www.openlune.io` is a CNAME to `apolune-io.onrender.com` and redirects
  with HTTP 301 to `https://openlune.io/`. Preserve that existing service until a
  deliberate migration is ready.
- DNS uses Cloudflare nameservers `aaden.ns.cloudflare.com` and
  `mariah.ns.cloudflare.com`. The connected Cloudflare account can read this
  active zone and reports DNS edit permission. Coordinate DNS changes through
  that account and Pages setup through the repository administrator. Existing
  Render service administration and the migration plan still need confirmation.

No hosting settings or DNS records were changed. No `public/CNAME` is included.
Before publication, confirm Pages eligibility and settings, review the current
Render site, settle the publication ref, and complete the later content,
deployment and domain steps in the root plan. Publish the checked `dist/` artifact
only after those prerequisites are met. The scaffold itself is ready for local
development.

Setup references: [Starlight starter](https://starlight.astro.build/getting-started/),
[Starlight page routing](https://starlight.astro.build/guides/pages/),
[Astro setup](https://docs.astro.build/en/install-and-setup/) and
[Node support status](https://nodejs.org/en/about/previous-releases).
