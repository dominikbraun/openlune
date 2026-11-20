// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

// https://astro.build/config
export default defineConfig({
	site: 'https://openlune.io',
	output: 'static',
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
				{ tag: 'meta', attrs: { property: 'og:image', content: 'https://openlune.io/og-image.png' } },
				{ tag: 'meta', attrs: { property: 'og:image:width', content: '1280' } },
				{ tag: 'meta', attrs: { property: 'og:image:height', content: '640' } },
				{ tag: 'meta', attrs: { name: 'twitter:card', content: 'summary_large_image' } },
				{ tag: 'meta', attrs: { name: 'twitter:image', content: 'https://openlune.io/og-image.png' } },
			],
			customCss: ['./src/styles/custom.css'],
			components: {
				Header: './src/components/Header.astro',
				ThemeProvider: './src/components/SystemTheme.astro',
				ThemeSelect: './src/components/ThemeSelect.astro',
			},
			social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/dominikbraun/openlune' }],
			editLink: {
				baseUrl: 'https://github.com/dominikbraun/openlune/edit/main/docs/',
			},
			sidebar: [
				{ label: 'Overview', slug: 'docs' },
				{ label: 'Page preview', slug: 'docs/scaffold', badge: 'Preview' },
			],
			tableOfContents: false,
			pagination: false,
			credits: false,
			disable404Route: true,
		}),
	],
});
