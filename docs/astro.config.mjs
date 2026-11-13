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
			description: 'A shared home for your AI development setup. OpenLune is in development.',
			logo: {
				src: '../assets/wordmark.svg',
				alt: '',
				replacesTitle: true,
			},
			customCss: ['./src/styles/custom.css'],
			components: {
				Header: './src/components/Header.astro',
				Hero: './src/components/Hero.astro',
			},
			social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/dominikbraun/openlune' }],
			editLink: {
				baseUrl: 'https://github.com/dominikbraun/openlune/edit/main/docs/',
			},
			sidebar: [
				{
					label: 'Documentation',
					items: [
						{ label: 'Overview', slug: 'docs' },
						{ label: 'Page preview', slug: 'docs/scaffold', badge: 'Preview' },
					],
				},
			],
			tableOfContents: { minHeadingLevel: 2, maxHeadingLevel: 3 },
			pagination: false,
			credits: false,
			disable404Route: true,
			head: [{ tag: 'meta', attrs: { name: 'robots', content: 'noindex, follow' } }],
		}),
	],
});
