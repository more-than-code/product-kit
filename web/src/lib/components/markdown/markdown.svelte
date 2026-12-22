<script lang="ts">
	import { renderMarkdown, type MarkdownHeading, type MarkdownOptions } from "./render.js";
	import { sanitizeMarkdown, type SanitizeOptions } from "./sanitize.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * Markdown from untrusted text (DD's MarkdownBody): `renderMarkdown` (layer 1, the boundary),
	 * then `sanitizeMarkdown` (layer 2) where there is a DOM, then the HTML. Code blocks get a Copy
	 * button. Styles use `em` and theme tokens under `:where()`, so a product's own rules win.
	 *
	 * DOMPurify writes entities differently from marked (`&#39;` becomes `'`), so on a page the
	 * server rendered, the first client render must keep layer 1's HTML or Svelte keeps the
	 * server's and warns. Set `serverRendered` there: the cleaned HTML then replaces it after
	 * mount. Without it (a single-page app) the HTML is cleaned before it is first written.
	 */
	let {
		source,
		breaks,
		options = {},
		sanitize = {},
		dense = false,
		demoteHeadings = false,
		copyCode = true,
		copyLabel,
		copiedLabel,
		copyFailedLabel,
		serverRendered = false,
		onheadings,
		class: className,
	}: {
		source: string;
		/** Shorthand for `options.breaks`. */
		breaks?: boolean;
		options?: MarkdownOptions;
		sanitize?: SanitizeOptions;
		dense?: boolean;
		/** Headings at body size, for text under a section's own heading. */
		demoteHeadings?: boolean;
		copyCode?: boolean;
		copyLabel?: string;
		copiedLabel?: string;
		copyFailedLabel?: string;
		serverRendered?: boolean;
		onheadings?: (headings: MarkdownHeading[]) => void;
		class?: string;
	} = $props();

	const rendered = $derived(renderMarkdown(source, breaks === undefined ? options : { ...options, breaks }));
	let mounted = $state(false);
	const html = $derived(serverRendered && !mounted ? rendered.html : sanitizeMarkdown(rendered.html, sanitize));
	let root = $state<HTMLElement | null>(null);

	$effect(() => {
		mounted = true;
	});

	$effect(() => {
		onheadings?.(rendered.headings);
	});

	// A Copy button per code block, built here (never from the source) after the HTML is in place;
	// it copies the block's exact text.
	$effect(() => {
		void html;
		const idle = copyLabel ?? kitText("copy");
		if (!root || !copyCode) return;
		const timers: ReturnType<typeof setTimeout>[] = [];
		for (const pre of root.querySelectorAll("pre")) {
			const present = pre.querySelector(":scope > button[data-copy-code]");
			if (present) {
				present.textContent = idle; // Another language.
				continue;
			}
			const text = (pre.querySelector("code") ?? pre).textContent ?? "";
			const button = document.createElement("button");
			button.type = "button";
			button.dataset.copyCode = "";
			button.textContent = idle;
			button.addEventListener("click", async () => {
				try {
					await navigator.clipboard.writeText(text);
					button.textContent = copiedLabel ?? kitText("copied");
				} catch {
					button.textContent = copyFailedLabel ?? kitText("copy_failed");
				}
				timers.push(setTimeout(() => (button.textContent = copyLabel ?? kitText("copy")), 1500));
			});
			pre.prepend(button);
		}
		return () => timers.forEach(clearTimeout);
	});
</script>

<div
	bind:this={root}
	data-slot="markdown"
	class={cn("kit-markdown break-words", dense ? "text-[13px]" : "text-sm", className)}
	class:demote-headings={demoteHeadings}
>
	<!-- Rendered by layer 1 and cleaned by layer 2 above. -->
	{@html html}
</div>

<style>
	:global(:where(.kit-markdown)) {
		line-height: 1.55;
	}
	:global(:where(.kit-markdown) > :where(:first-child)) {
		margin-top: 0;
	}
	:global(:where(.kit-markdown) > :where(:last-child)) {
		margin-bottom: 0;
	}
	:global(:where(.kit-markdown) :where(h1, h2, h3, h4, h5, h6)) {
		margin: 0.875em 0 0.375em;
		font-weight: 700;
		line-height: 1.3;
	}
	:global(:where(.kit-markdown) :where(h1)) {
		font-size: 1.4em;
	}
	:global(:where(.kit-markdown) :where(h2)) {
		font-size: 1.2em;
	}
	:global(:where(.kit-markdown) :where(h3)) {
		font-size: 1.1em;
	}
	:global(:where(.kit-markdown) :where(h4, h5, h6)) {
		font-size: 1em;
	}
	:global(:where(.kit-markdown.demote-headings) :where(h1, h2, h3, h4, h5, h6)) {
		margin: 0.75em 0 0.25em;
		font-size: 1em;
		font-weight: 600;
	}
	:global(:where(.kit-markdown) :where(p)) {
		margin: 0.375em 0;
	}
	:global(:where(.kit-markdown) :where(ul, ol)) {
		margin: 0.375em 0;
		padding-left: 1.25em;
	}
	:global(:where(.kit-markdown) :where(ul)) {
		list-style: disc;
	}
	:global(:where(.kit-markdown) :where(ol)) {
		list-style: decimal;
	}
	:global(:where(.kit-markdown) :where(li)) {
		margin: 0.125em 0;
	}
	:global(:where(.kit-markdown) :where(blockquote)) {
		margin: 0.5em 0;
		padding-left: 0.75em;
		border-left: 3px solid var(--border);
		color: var(--muted-foreground);
	}
	:global(:where(.kit-markdown) :where(code)) {
		font-family: var(--font-mono);
		font-size: 0.9em;
		padding: 0.075em 0.25em;
		border-radius: 0.25em;
		background: var(--muted);
	}
	/* Long lines wrap, so a block reads without sideways scrolling on a phone. */
	:global(:where(.kit-markdown) :where(pre)) {
		margin: 0.5em 0;
		padding: 0.625em 0.75em;
		overflow-x: auto;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		border-radius: 0.375em;
		background: var(--muted);
	}
	:global(:where(.kit-markdown) :where(pre code)) {
		padding: 0;
		background: none;
	}
	:global(:where(.kit-markdown) :where(pre > button[data-copy-code])) {
		float: right;
		margin: -0.25em -0.25em 0.25em 0.5em;
		padding: 0.125em 0.5em;
		border: 1px solid var(--border);
		border-radius: 0.25em;
		background: var(--background);
		color: var(--foreground);
		font-family: var(--font-sans, inherit);
		font-size: 0.75rem;
		line-height: 1.4;
		cursor: pointer;
		user-select: none;
	}
	/* A phone target is at least 44 px (the kit button's own rule, at the same width). */
	@media (max-width: 639.98px) {
		:global(:where(.kit-markdown) :where(pre > button[data-copy-code])) {
			min-width: 44px;
			min-height: 44px;
			margin: -0.375em -0.5em 0.25em 0.5em;
		}
	}
	:global(:where(.kit-markdown) :where(pre > button[data-copy-code]:hover)) {
		background: var(--muted);
	}
	:global(:where(.kit-markdown) :where(pre > button[data-copy-code]:focus-visible)) {
		outline: 2px solid var(--ring);
		outline-offset: 1px;
	}
	:global(:where(.kit-markdown) :where(a)) {
		color: var(--primary);
		text-decoration: underline;
		text-underline-offset: 2px;
	}
	:global(:where(.kit-markdown) :where(.link-host)) {
		color: var(--muted-foreground);
		font-size: 0.9em;
	}
	:global(:where(.kit-markdown) :where(.md-table)) {
		margin: 0.5em 0;
		overflow-x: auto;
	}
	:global(:where(.kit-markdown) :where(table)) {
		border-collapse: collapse;
	}
	:global(:where(.kit-markdown) :where(th, td)) {
		border: 1px solid var(--border);
		padding: 0.25em 0.5em;
		text-align: left;
	}
	:global(:where(.kit-markdown) :where(th)) {
		font-weight: 700;
		background: var(--muted);
	}
	:global(:where(.kit-markdown) :where(img)) {
		max-width: 100%;
	}
	:global(:where(.kit-markdown) :where(hr)) {
		margin: 0.75em 0;
		border: 0;
		border-top: 1px solid var(--border);
	}
</style>
