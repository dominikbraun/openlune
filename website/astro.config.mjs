// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

const site = 'https://openlune.io';
const socialImage = new URL('/og-image.png', site).href;

export default defineConfig({
	site,
	trailingSlash: 'always',
	integrations: [
		starlight({
			title: 'OpenLune',
			description: 'AI Development Environments as Code',
			logo: {
				src: '../assets/wordmark.svg',
				alt: '',
				replacesTitle: true,
			},
			head: [
				{ tag: 'meta', attrs: { property: 'og:image', content: socialImage } },
				{ tag: 'meta', attrs: { property: 'og:image:width', content: '1280' } },
				{ tag: 'meta', attrs: { property: 'og:image:height', content: '640' } },
				{ tag: 'meta', attrs: { name: 'twitter:card', content: 'summary_large_image' } },
				{ tag: 'meta', attrs: { name: 'twitter:image', content: socialImage } },
			],
			customCss: ['./src/styles/custom.css'],
			components: {
				Header: './src/components/Header.astro',
				ThemeProvider: './src/components/SystemTheme.astro',
				ThemeSelect: './src/components/ThemeSelect.astro',
			},
			social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/dominikbraun/openlune' }],
			editLink: {
				baseUrl: 'https://github.com/dominikbraun/openlune/edit/main/website/',
			},
			sidebar: [
				{
					label: 'Start here',
					items: [
						{ label: 'Overview', slug: 'docs' },
						{ label: 'Getting started', slug: 'docs/getting-started' },
					],
				},
				{
					label: 'Guides',
					items: [
						{ label: 'Instructions & rules', slug: 'docs/guides/instructions' },
						{ label: 'Portable agents', slug: 'docs/guides/agents' },
						{ label: 'Skills', slug: 'docs/guides/skills' },
						{ label: 'MCP servers', slug: 'docs/guides/mcp' },
						{ label: 'Keeping secrets out of Git', slug: 'docs/guides/secrets' },
						{ label: 'To commit or not commit?', slug: 'docs/guides/to-commit-or-not-commit' },
						{ label: 'Deviations, drift, and CI', slug: 'docs/guides/team-workflows' },
					],
				},
				{
					label: 'Reference',
					items: [
						{ label: 'Manifest YAML', slug: 'docs/reference/manifest' },
						{ label: 'CLI', slug: 'docs/reference/cli' },
						{ label: 'Supported clients', slug: 'docs/reference/clients' },
					],
				},
			],
			tableOfContents: false,
			expressiveCode: {
				customizeTheme(theme) {
					delete theme.styleOverrides.frames;
					return theme;
				},
				styleOverrides: {
					borderRadius: '0.5rem',
					borderWidth: '1px',
					borderColor: 'var(--openlune-code-border)',
					codeBackground: 'var(--openlune-code-bg)',
					codePaddingBlock: '1rem',
					codePaddingInline: '1.125rem',
					codeFontSize: '0.84375rem',
					codeLineHeight: '1.65',
					uiPaddingBlock: '0.5rem',
					uiPaddingInline: '1rem',
					uiFontSize: '0.8125rem',
					uiFontWeight: '400',
					frames: {
						frameBoxShadowCssValue: 'none',
						editorBackground: 'var(--openlune-code-bg)',
						terminalBackground: 'var(--openlune-code-bg)',
						editorTabBarBackground: 'var(--openlune-code-header-bg)',
						editorTabBarBorderColor: 'var(--openlune-code-border)',
						editorTabBarBorderBottomColor: 'var(--openlune-code-border)',
						editorActiveTabBackground: 'transparent',
						editorActiveTabForeground: 'var(--sl-color-gray-3)',
						editorActiveTabBorderColor: 'transparent',
						editorActiveTabIndicatorTopColor: 'transparent',
						editorActiveTabIndicatorBottomColor: 'transparent',
						editorActiveTabIndicatorHeight: '0px',
						terminalTitlebarBackground: 'var(--openlune-code-header-bg)',
						terminalTitlebarForeground: 'var(--sl-color-gray-3)',
						terminalTitlebarBorderBottomColor: 'var(--openlune-code-border)',
						terminalTitlebarDotsForeground: 'var(--sl-color-gray-4)',
						terminalTitlebarDotsOpacity: '0.3',
						inlineButtonBackground: 'var(--sl-color-white)',
						inlineButtonBackgroundIdleOpacity: '0',
						inlineButtonBackgroundHoverOrFocusOpacity: '0.08',
						inlineButtonBackgroundActiveOpacity: '0.14',
						inlineButtonForeground: 'var(--sl-color-gray-3)',
						inlineButtonBorder: 'transparent',
						inlineButtonBorderOpacity: '0',
						tooltipSuccessBackground: 'var(--openlune-tooltip-bg)',
						tooltipSuccessForeground: 'var(--openlune-tooltip-text)',
					},
				},
			},
			pagination: false,
			credits: false,
			disable404Route: true,
		}),
	],
});
