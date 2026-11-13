// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

export default defineConfig({
	site: 'https://openlune.io',
	output: 'static',
	trailingSlash: 'always',
	integrations: [
		starlight({
			title: 'OpenLune',
			sidebar: [
				{
					label: 'Documentation',
					autogenerate: { directory: 'docs' },
				},
			],
		}),
	],
});
