import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vitest/config";

export default defineConfig({
	plugins: [svelte()],
	resolve: process.env.VITEST ? { conditions: ["browser"] } : undefined,
	test: {
		include: ["src/**/*.test.ts", "src/**/*.test.svelte.ts"],
		environment: "jsdom",
	},
});
