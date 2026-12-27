import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vitest/config";

export default defineConfig({
	plugins: [svelte()],
	test: {
		projects: [
			// The pages as a site prerenders them, and the two plain Node modules.
			{ extends: true, test: { name: "server", include: ["src/**/*.server.test.ts"], environment: "node" } },
			// What the components do where a site runs SvelteKit in the browser.
			{ extends: true, resolve: { conditions: ["browser"] }, test: { name: "browser", include: ["src/**/*.browser.test.ts"], environment: "jsdom" } },
		],
	},
});
