# Website design notes

The visual direction for the website. The source files own exact values.

## Direction

Keep the site minimal, refined and concise. Use generous space, clear typography
and restrained interactions. Give content and the OpenLune artwork priority over
decoration. Add UI only when it serves a concrete navigation or reading need.

Use a neutral gray palette for backgrounds, text, borders, links and selection
states. The homepage wordmark and favicon keep the artwork's original gradient;
the docs header renders the wordmark monochrome through CSS. Import the master
artwork from `../assets/` instead of keeping recolored copies. Use system fonts.

## Homepage

One compact composition, centered slightly above the viewport's middle for
optical balance:

- The OpenLune wordmark.
- The slogan **AI Development Environments as Code**, in medium weight.
- Two buttons, **Documentation** (high contrast) and **GitHub** (outlined).
  They stay hidden until launch.

No navigation bar, footer, diagrams or marketing sections. The slogan sits
closer to the wordmark than to the buttons. Text and buttons wrap on narrow
screens. Hover states change the surface only slightly.

## Documentation

Keep Starlight's reading layout, search and mobile navigation. The header holds
the wordmark, search and repository link and spans the full width; on desktop
the wordmark aligns with the sidebar link text, on mobile with the page content.
Do not add a Docs navigation item.

Use direct sidebar links until content needs groups. The "On this page"
navigation and prev/next pagination stay off. Sidebar links have relaxed
padding; the selected link uses a gray surface and slightly heavier text, without
a bright fill or vertical rules. Dividers are absent or barely perceptible;
whitespace separates the title from the body.

The desktop search trigger is comfortably wider than its label and shares the
selected link's surface. On mobile, search and menu are matching square buttons.

## Appearance and accessibility

Follow the system light or dark preference, including changes while the page is
open. There is no theme selector.

Keep readable contrast, visible keyboard focus, 44px touch targets and
consistent small corner radii. Honor reduced-motion preferences. Subtle styling
must not hide which item is selected or focused. When changing visuals, check
narrow screens, both color schemes, keyboard navigation and search.
