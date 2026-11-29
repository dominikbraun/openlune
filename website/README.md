# OpenLune website

The static OpenLune website: a custom homepage at `/` and the
[Starlight](https://starlight.astro.build/) documentation at `/docs/`. It is an
independent npm project; building it needs neither Go nor secrets.

## Commands

Use the Node version in `.nvmrc`. Run these from this directory:

```sh
npm ci
npm run dev          # development server with live reload
npm run check        # Astro and TypeScript diagnostics
npm run build        # static site and search index in dist/
npm run check:links  # internal links and anchors in dist/; build first
npm run preview      # serve dist/; build first
```

The [website workflow](../.github/workflows/website.yml) runs `check`, `build`
and `check:links` and uploads `dist/` as an artifact. Deployment is not
configured.

## Layout

| Source | Route |
| --- | --- |
| `src/pages/index.astro` | `/`, a standalone page without the Starlight shell |
| `src/content/docs/docs/*.md` | `/docs/…`, Starlight pages |
| `src/pages/404.astro` | `404.html` |
| `src/pages/favicon.svg.ts` | `/favicon.svg`, the master `../assets/icon.svg` |
| `public/` | copied to the site root unchanged |

The nested `docs/` content directory produces the `/docs/` URL prefix. Do not
add `src/content/docs/index.md`; the homepage takes precedence and it would not
be rendered. Add new documentation pages to the `sidebar` in `astro.config.mjs`.

`src/styles/custom.css` holds the palette and shared styles for both the
homepage and Starlight. `src/components/` overrides Starlight's header and theme
handling.

## Design

- Minimal and restrained: neutral grays, system fonts, generous space. Add UI
  only for a concrete navigation or reading need.
- Import artwork from `../assets/` without copies. The homepage keeps the
  wordmark's gradient; the docs header renders it monochrome through CSS.
- The homepage is the wordmark, the slogan and two buttons (Documentation,
  GitHub), which stay hidden until launch. No navigation, footer or marketing
  sections.
- The docs keep Starlight's layout, search and mobile navigation, with direct
  sidebar links. No Docs nav item, "On this page" navigation or pagination.
- Follow the system color scheme; there is no theme selector.
- Keep readable contrast, visible focus, 44px touch targets and reduced-motion
  support. Check narrow screens, both color schemes and keyboard navigation
  when changing visuals.

## Conventions

- Link internal pages root-relative with a trailing slash, such as `/docs/`.
  The link check only follows local URLs.
- The build warns that the optional `i18n` collection is missing; the site is
  English-only.
