# OpenLune website scaffold

This independent npm project builds a static Astro website with Starlight.
The pages contain placeholders only. Product documentation and homepage design
are deferred until the project is ready for them.

## Setup

Use Node **24.22.3**, pinned in `.node-version`. Node 24 is a supported LTS
release. The scaffold was checked with npm **11.6.2**. No Go build, AI client,
personal tool configuration or environment variables are needed for this site.

From the repository root:

```sh
cd docs
# With nvm, if that is your Node manager:
nvm install "$(cat .node-version)"
nvm use "$(cat .node-version)"
npm ci
```

Other Node managers can read `.node-version` or install that version explicitly.
Commit `package-lock.json` when dependencies change. Do not commit `node_modules/`,
`dist/` or `.astro/`; the local `.gitignore` excludes them.

## Commands

Run these commands inside `docs/`:

| Command | Purpose |
| --- | --- |
| `npm run dev` | Start the development server at `http://localhost:4321/`. |
| `npm run check` | Check Astro files, content schemas and TypeScript. |
| `npm run build` | Generate the static site and search index in `dist/`. |
| `npm run preview` | Serve the production output at `http://localhost:4321/`. |
| `npm run check:links` | Check every generated HTML page's internal links, assets and anchors with Linkinator. Build first. |
| `npm run astro -- --help` | Show the Astro CLI options. |

The validation sequence for a clean checkout is:

```sh
npm ci
npm run check
npm run build
npm run check:links
npm run preview
```

Open `/`, `/docs/` and `/docs/scaffold/placeholder/` directly in the production
preview. Check an unknown route for the custom 404 page. The nested placeholder
also exercises a heading anchor; replace it when real content is introduced.
The link checker resolves the canonical domain to local output and does not
check third-party availability. Linkinator starts and stops its own local server
on port 4322; keep that port available when running the check.

## Source locations

| Location | Purpose |
| --- | --- |
| `astro.config.mjs` | Static output, canonical site URL, trailing slashes and Starlight. |
| `src/content.config.ts` | Starter-supported Starlight content loader and schema. |
| `src/pages/index.astro` | Custom homepage at `/`. |
| `src/pages/404.astro` | Static `404.html` with recovery links. |
| `src/pages/favicon.svg.ts` | Generate the favicon from the unchanged master at `../assets/icon.svg`. |
| `src/layouts/Scaffold.astro` | Minimal shared layout for the custom placeholder pages. |
| `src/content/docs/docs/` | Markdown pages under `/docs/`. |
| `public/` | Files copied unchanged into the build, when needed. |

Do not add `src/content/docs/index.md`: it would compete with the custom homepage.
Keep `base` unset because one build serves the entire domain. Page links use
root-relative paths with trailing slashes, such as `/docs/`. File URLs such as
`/404.html` keep their extensions. The existing master artwork in `../assets/`
supplies the favicon without maintaining a copy. Full branding remains a later step.

## Publication

The canonical URL is `https://openlune.io`; setting it does not deploy anything.
There is no deployment workflow or `public/CNAME` yet. The current placeholders
request that search engines not index them.

The future CI workflow should use `docs/.node-version` as its Node version file,
run the clean validation sequence above from `docs/`, and publish the checked
`docs/dist/` artifact. CI and deployment belong to step 5 of
[the website plan](../WEBSITE_PLAN.md).

The existing domain already serves a Render site. GitHub Pages eligibility,
deployment policy and migration of that site must be settled before publication.
[Foundation notes](IMPLEMENTATION_NOTES.md) record the baseline, external checks
and validation for steps 1 and 2. These notes live here to keep this change
entirely inside `docs/`.

## Upstream references

- [Official Starlight starter](https://starlight.astro.build/getting-started/)
- [Starlight content and custom pages](https://starlight.astro.build/guides/pages/)
- [Astro configuration](https://docs.astro.build/en/reference/configuration-reference/)
- [Node release support](https://nodejs.org/en/about/previous-releases)
- [Linkinator CLI](https://github.com/JustinBeckwith/linkinator)
