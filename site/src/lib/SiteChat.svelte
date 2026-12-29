<script lang="ts">
	import { runSiteChat } from "./chat.js";

	/**
	 * A chat for visitors: a button in the corner of the page, and the panel it opens with the product's own
	 * chat page in a frame. The chat's server is asked for nothing until the button is pressed. The browser
	 * opens and closes the panel, so it needs no JavaScript. With its script it also closes on Escape while the
	 * visitor types in the frame, grows to a pane beside the page, and stays open when a link in the chat changes
	 * the page. Put it once on a page, after the footer.
	 */
	let {
		page,
		title,
		labels = {},
		microphone = false,
		script,
	}: {
		/** The chat page's whole address, with what it reads, such as the language. On another origin than the site. */
		page: string;
		/** The panel's title, such as "Ask about Example". */
		title: string;
		/** The words in the page's language: the button, the names of the size button and Close, and the line shown until the chat has loaded. */
		labels?: Partial<Record<"open" | "enlarge" | "close" | "wait", string>>;
		/** Lets the chat's page, and no other, ask for the microphone. For a chat that takes dictation; it needs the script. */
		microphone?: boolean;
		/** Where the site serves `siteChatScript()`, such as `/site-chat.js`. Leave out where the site runs Svelte in the browser. */
		script?: string;
	} = $props();

	const words = $derived({ open: "Ask a question", enlarge: "Enlarge", close: "Close", wait: "Opening the chat…", ...labels });

	$effect(() => runSiteChat());
</script>

{#snippet face()}
	<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a8 8 0 0 1-11.6 7.1L4 20l1-4.6A8 8 0 1 1 21 12z" /></svg>
	<span>{words.open}</span>
{/snippet}

<div class="kit-site-chat" data-site-chat>
	<button type="button" class="open" popovertarget="kit-site-chat">{@render face()}</button>
	<!-- Only where the browser has no popovers. -->
	<a class="open plain" href={page} target="_blank" rel="noopener">{@render face()}</a>
	<div class="panel" id="kit-site-chat" popover="auto" role="dialog" aria-labelledby="kit-site-chat-title">
		<div class="bar">
			<h2 id="kit-site-chat-title">{title}</h2>
			<!-- Shown by the script, without which it could do nothing. -->
			<button type="button" class="size" aria-pressed="false" aria-label={words.enlarge} hidden>
				<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
					<path class="grow" d="M14 4h6v6M20 4l-7 7M10 20H4v-6M4 20l7-7" />
					<path class="shrink" d="M19 11h-6V5M13 11l7-7M5 13h6v6M11 13l-7 7" />
				</svg>
			</button>
			<button type="button" class="close" popovertarget="kit-site-chat" popovertargetaction="hide" aria-label={words.close}>
				<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
			</button>
		</div>
		<div class="frame">
			<p>{words.wait}</p>
			<!-- The chat's page may not move the visitor's tab, use the camera or location, or learn which page they read. site-check knows these limits. -->
			<iframe
				src={page}
				{title}
				loading="lazy"
				sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-popups-to-escape-sandbox"
				allow={microphone ? "microphone" : ""}
				referrerpolicy="strict-origin"
			></iframe>
		</div>
	</div>
	{#if script}<script src={script} defer></script>{/if}
</div>

<style>
	.kit-site-chat {
		--edge-end: max(16px, env(safe-area-inset-left), env(safe-area-inset-right));
		--edge-bottom: max(16px, env(safe-area-inset-bottom));
	}
	/* Under the header and the docs navigation, so the button never lies on an open Menu. */
	.open {
		position: fixed;
		z-index: 9;
		inset-inline-end: var(--edge-end);
		bottom: var(--edge-bottom);
		display: none;
		align-items: center;
		gap: 8px;
		box-sizing: border-box;
		max-width: calc(100% - 32px);
		min-height: 48px;
		padding: 0 18px 0 14px;
		border: 0;
		border-radius: 999px;
		background: var(--site-primary);
		color: var(--site-on-primary);
		box-shadow:
			0 1px 2px rgb(0 0 0 / 0.2),
			0 6px 20px rgb(0 0 0 / 0.18);
		cursor: pointer;
		font: inherit;
		font-size: 1rem;
		font-weight: 600;
		line-height: 1.2;
		text-decoration: none;
	}
	.open:hover {
		background: color-mix(in srgb, var(--site-primary) 88%, var(--site-fg));
	}
	.open:focus-visible,
	.size:focus-visible,
	.close:focus-visible {
		outline: 3px solid var(--site-fg);
		outline-offset: 2px;
	}
	.size:focus-visible,
	.close:focus-visible {
		outline-offset: -3px;
	}
	svg {
		flex: none;
	}
	.plain {
		display: inline-flex;
	}
	.panel {
		position: fixed;
		inset: auto;
		inset-inline-end: var(--edge-end);
		bottom: var(--edge-bottom);
		display: none;
		flex-direction: column;
		box-sizing: border-box;
		width: min(384px, 100vw - 32px);
		height: min(560px, 100dvh - 32px);
		margin: 0;
		padding: 0;
		overflow: hidden;
		border: 1px solid var(--site-border);
		border-radius: var(--site-chat-radius, 12px);
		background: var(--site-bg);
		color: var(--site-fg);
		box-shadow:
			0 2px 6px rgb(0 0 0 / 0.16),
			0 16px 48px rgb(0 0 0 / 0.24);
	}
	@supports selector(:popover-open) {
		button.open {
			display: inline-flex;
		}
		.plain {
			display: none;
		}
		.panel:popover-open {
			display: flex;
		}
		/* The button lies under the open panel and keeps the focus: its ring would show past the panel's edge. */
		.kit-site-chat:has(.panel:popover-open) .open {
			outline: none;
			box-shadow: none;
		}
	}
	.panel:global([data-large]) {
		width: min(640px, 100vw - 32px);
		height: calc(100dvh - 32px);
	}
	/* Beside the page, which makes room for it. The script knows this width. */
	@media (min-width: 1200px) {
		.panel:global([data-large]) {
			inset-block: 0;
			inset-inline-end: 0;
			width: 26rem;
			height: 100dvh;
			border-width: 0;
			border-inline-start-width: 1px;
			border-radius: 0;
			box-shadow: none;
		}
		.kit-site-chat:has(.panel:global([data-large]):popover-open) .open {
			visibility: hidden;
		}
		:global(body:has([data-site-chat] > [data-large]:popover-open)) {
			padding-inline-end: 26rem;
		}
	}
	.bar {
		display: flex;
		flex: none;
		align-items: center;
		gap: 4px;
		min-height: 52px;
		padding-inline: 16px 4px;
		border-bottom: 1px solid var(--site-border);
	}
	h2 {
		flex: 1;
		min-width: 0;
		margin: 0;
		color: inherit;
		font-size: 1rem;
		font-weight: 600;
		line-height: 1.3;
		overflow-wrap: anywhere;
	}
	.size,
	.close {
		display: grid;
		flex: none;
		place-items: center;
		width: 44px;
		height: 44px;
		padding: 0;
		border: 0;
		border-radius: min(var(--site-radius, 8px), 12px);
		background: none;
		color: inherit;
		cursor: pointer;
	}
	.size:hover,
	.close:hover {
		background: color-mix(in srgb, var(--site-fg) 8%, transparent);
	}
	.size[hidden],
	.size:global([aria-pressed="true"]) .grow,
	.size[aria-pressed="false"] .shrink {
		display: none;
	}
	.frame {
		position: relative;
		flex: 1;
		min-height: 0;
	}
	.frame p {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		margin: 0;
		color: var(--site-muted);
		font-size: 0.875rem;
	}
	iframe {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		border: 0;
	}
	/* A phone: the whole screen, as the apps' own chat is. */
	@media (max-width: 640px) {
		.size {
			display: none;
		}
		.panel,
		.panel:global([data-large]) {
			inset: 0;
			width: 100%;
			height: 100dvh;
			border: 0;
			border-radius: 0;
		}
		.bar {
			padding-top: env(safe-area-inset-top);
		}
	}
	/* With JavaScript off the chat in the frame could not work. */
	@media print, (scripting: none) {
		.kit-site-chat {
			display: none;
		}
	}
</style>
