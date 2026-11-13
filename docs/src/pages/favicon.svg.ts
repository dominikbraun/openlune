import type { APIRoute } from 'astro';
import icon from '../../../assets/icon.svg?raw';

// Emit the master artwork unchanged when Astro builds the static site.
export const GET: APIRoute = () =>
	new Response(icon, {
		headers: { 'Content-Type': 'image/svg+xml' },
	});
