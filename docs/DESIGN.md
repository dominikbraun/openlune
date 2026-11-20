# Website design notes

These notes record the visual decisions agreed on 2026-11-13. They guide future
website changes; the source files own the exact CSS values. Product scope and
technical boundaries remain in the repository's brief and architecture.

## Direction

Keep the site minimal, refined and concise. Use generous space, clear typography
and restrained interactions. Give content and the OpenLune artwork priority over
decoration. Add UI when it serves a concrete navigation or reading need.

Use a neutral gray palette for backgrounds, text, borders, links and selection
states. Preserve the original gradient in the homepage wordmark and icon. Render
the navbar wordmark white in dark mode and black in light mode using CSS. Import
the master artwork from `../assets/`; do not maintain recolored copies.

Use system fonts. The homepage slogan has medium weight (`500`), giving it a
little more presence without competing with the wordmark.

## Homepage

Center one compact composition slightly above the viewport's geometric center
for optical balance:

- The OpenLune wordmark.
- The slogan: **AI Development Environments as Code**.
- Two buttons: **Documentation** and **GitHub**.

Keep the homepage free of a navigation bar, footer, decorative diagrams and extra
marketing sections. Button hover states should change the surface only slightly.
Let the slogan wrap naturally and the buttons wrap when space is limited.
Keep more space between the slogan and buttons than between the slogan and wordmark.
The Documentation button contrasts with the page: near-white with dark text in
dark mode, and dark with light text in light mode.

## Documentation shell

Keep Starlight's reading layout, search and mobile navigation. The header contains
the wordmark, search and repository link, spanning the available width. Align the
wordmark with the sidebar link text. There is no extra Docs navigation item.
On mobile, align the wordmark with the page content instead.

Use direct sidebar links for the current small set of pages. A parent
"Documentation" group adds an unnecessary level. Reconsider grouping when actual
content needs it. Keep the "On this page" navigation disabled for now.

Give sidebar links relaxed vertical padding and space between rows. The selected
item uses a dark gray surface and light text in dark mode, and a light gray
surface with dark text in light mode, with a modest font-weight change.
Avoid a bright selection fill and vertical rules beside the items.

Remove the outer sidebar divider and keep the header border barely perceptible. There is no divider
under the page title. Use whitespace to distinguish the title from the body.

The desktop search trigger should be comfortably wider than its label and shortcut.
Its background matches the selected sidebar item in both themes.
Its border and hover changes stay quiet. The mobile trigger remains compact.
Mobile search and menu buttons share the same surface, centered icon size and
44px square touch target.
Keyboard focus must remain visible, including the lighter search focus outline.

## Appearance and accessibility

Follow the system light or dark preference, including changes while the page is
open. Do not show a theme selector or restore an old manual theme preference.

Keep readable contrast, visible focus indicators, skip links and usable touch
targets. Keep navigation links and header controls at least 44px high, and use
consistent small corner radii for controls. Honor reduced-motion preferences.
Subtle styling must not obscure which
item is selected or which control has keyboard focus.

When reviewing visual changes, check narrow screens, both palettes, keyboard
navigation and search. Documentation content remains placeholder text until the
project is ready for public guides and references.

## Source map

- [Homepage](src/pages/index.astro): composition, slogan and button styling.
- [Shared CSS](src/styles/custom.css): palette, typography, navigation and interaction states.
- [Header](src/components/Header.astro): documentation header composition and search width.
- [Astro configuration](astro.config.mjs): sidebar, page contents and component overrides.
- [System theme](src/components/SystemTheme.astro): automatic appearance.
- [Theme selector override](src/components/ThemeSelect.astro): removes desktop and mobile selectors.

Build and verification commands are in the [website README](README.md).
