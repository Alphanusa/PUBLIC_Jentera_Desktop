import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [svelte()],
	resolve: {
		// The components of the web app live in the submodule, which has its own Svelte. Two
		// copies of its runtime can not share state.
		dedupe: ['svelte'],
		alias: { '#web': new URL('../frontend/src', import.meta.url).pathname }
	},
	server: { fs: { allow: ['..'] } }
});
