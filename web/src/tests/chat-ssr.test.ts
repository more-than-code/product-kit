// @vitest-environment node
import { fileURLToPath } from "node:url";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { createServer, type ViteDevServer } from "vite";
import { afterAll, beforeAll, expect, it } from "vitest";

/** The other tests compile components for the browser; this one renders them as a server does. */
let vite: ViteDevServer;
beforeAll(async () => {
	const root = fileURLToPath(new URL("../..", import.meta.url));
	vite = await createServer({ root, configFile: false, logLevel: "error", appType: "custom", server: { middlewareMode: true, hmr: false, ws: false, watch: null }, optimizeDeps: { noDiscovery: true }, plugins: [svelte()] });
}, 30_000);
afterAll(() => vite.close());

it("a chat for a landing site's frame renders on a server, with no microphone until the site has answered", async () => {
	expect(typeof window).toBe("undefined");
	const { render } = await vite.ssrLoadModule("svelte/server");
	const { Chat, ChatSession } = await vite.ssrLoadModule("/src/lib/components/chat/index.ts");
	const html = (closeTo?: string) => render(Chat, { props: { session: new ChatSession({ url: "/api/ask" }), dictation: true, closeTo } }).body as string;
	expect(html("https://example.com")).toContain('data-slot="chat-box"');
	expect(html()).toContain("data-slot=\"dictation");
	expect(html("https://example.com")).not.toContain("data-slot=\"dictation");
}, 30_000);
