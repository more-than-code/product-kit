import { fileURLToPath } from "node:url";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vitest/config";

export default defineConfig({
	plugins: [svelte()],
	resolve: process.env.VITEST
		? {
				conditions: ["browser"],
				alias: {
					// SvelteKit's runtime modules; only url-filters and section-nav import them.
					"$app/navigation": fileURLToPath(new URL("./src/tests/stubs/app-navigation.ts", import.meta.url)),
					"$app/state": fileURLToPath(new URL("./src/tests/stubs/app-state.svelte.ts", import.meta.url)),
				},
			}
		: undefined,
	test: {
		include: ["src/**/*.test.ts", "src/**/*.test.svelte.ts"],
		environment: "jsdom",
		setupFiles: ["src/tests/setup.ts"],
	},
});
