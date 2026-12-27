<script lang="ts">
	import type { Snippet } from "svelte";
	import "./docs-nav.css";
	import { markSection } from "./docs-nav.js";
	import type { DocsSection, SiteLink } from "./types.js";

	/**
	 * A docs page with its navigation. From 1024 px, a bar on the left that stays in view and lists the page's
	 * sections; below that, "On this page" under the header, which opens the same list. It works without
	 * JavaScript: the list is open while its mark is the address's `#`, so a chosen section, a press outside
	 * and Back all close it. A small script marks the section being read; without it only Chrome and Edge do.
	 */
	let {
		sections,
		pages = [],
		path,
		labels = {},
		script,
		children,
	}: {
		/** The page's sections in order: each `id` stands on the section or its heading. */
		sections: readonly DocsSection[];
		/** Every docs page, this one included, where the site has more than one. */
		pages?: readonly SiteLink[];
		/** This page's `href` in `pages`; its sections are listed under it. */
		path?: string;
		/** The words in the page's language: the list of sections, the list of pages, the other pages. */
		labels?: Partial<Record<"page" | "docs" | "more", string>>;
		/** Where the site serves `docsNavScript()`, such as `/docs-nav.js`. Leave out where the site runs Svelte in the browser. */
		script?: string;
		/** The page itself, from the title on. No `WayBack`: the bar takes its place. */
		children: Snippet;
	} = $props();

	const words = $derived({ page: "On this page", docs: "Docs", more: "More docs", ...labels });
	const others = $derived.by(() => {
		const rest = pages.filter(({ href }) => href !== path);
		// Fails the site's build, rather than leave the sections out of the bar.
		if (pages.length > 0 && rest.length === pages.length) throw new Error(`DocsNav: no page in "pages" has the "path" ${path}`);
		return rest;
	});

	$effect(() => {
		void sections; // Other sections, other links: mark again.
		return markSection();
	});
</script>

{#snippet sectionList()}
	<ul class="sections" role="list">
		{#each sections as { id, label } (id)}
			<li><a href="#{id}">{label}</a></li>
		{/each}
	</ul>
{/snippet}

{#snippet arrow(d: string)}
	<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path {d} /></svg>
{/snippet}

<div class="kit-docs">
	<nav aria-label={pages.length > 0 ? words.docs : words.page} data-site-docs-nav>
		<!-- Where the "#" goes when the list opens and closes. Never shown, so the page has nowhere to scroll to. -->
		<span id="on-this-page" hidden></span>
		<span id="on-this-page-closed" hidden></span>
		<a class="toggle open" href="#on-this-page" aria-expanded="false">{words.page}{@render arrow("m6 9 6 6 6-6")}</a>
		<a class="toggle close" href="#on-this-page-closed" aria-expanded="true">{words.page}{@render arrow("m18 15-6-6-6 6")}</a>
		<div class="drop">
			{@render sectionList()}
			{#if others.length > 0}
				<p class="title">{words.more}</p>
				<ul role="list">
					{#each others as { href, label } (href)}
						<li><a {href}>{label}</a></li>
					{/each}
				</ul>
			{/if}
		</div>
		<div class="side">
			{#if pages.length > 0}
				<p class="title">{words.docs}</p>
				<ul class="pages" role="list">
					{#each pages as { href, label } (href)}
						<li>
							<a {href} aria-current={href === path ? "page" : undefined}>{label}</a>
							{#if href === path}{@render sectionList()}{/if}
						</li>
					{/each}
				</ul>
			{:else}
				<p class="title">{words.page}</p>
				{@render sectionList()}
			{/if}
		</div>
	</nav>
	<div class="content">{@render children()}</div>
	{#if script}<script src={script} defer></script>{/if}
</div>

<style>
	nav {
		color: var(--site-muted);
		font-size: 0.9375rem;
		line-height: 1.35;
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		margin: 0;
	}
	a {
		color: inherit;
		text-decoration: none;
	}
	a:hover {
		color: var(--site-fg);
	}
	/* Inside the link: the bar scrolls by itself when it is long, which would cut an outline outside it. */
	a:focus-visible {
		outline-offset: -2px;
	}
	li a {
		display: flex;
		align-items: center;
		box-sizing: border-box;
		min-height: 36px;
		padding: 4px 12px;
		border-left: 2px solid var(--site-border);
	}
	.title {
		margin: 0 0 8px;
		padding-left: 14px;
		font-size: 0.75rem;
		font-weight: 600;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.pages > li > a {
		font-weight: 500;
	}
	.pages .sections a {
		padding-left: 26px;
		font-size: 0.875rem;
	}
	[aria-current] {
		color: var(--site-fg);
	}
	.content {
		min-width: 0;
		padding-top: 24px;
	}
	@media (min-width: 1024px) {
		.kit-docs {
			display: grid;
			grid-template-columns: 208px minmax(0, 1fr);
			column-gap: 48px;
		}
		nav {
			position: sticky;
			top: 32px;
			align-self: start;
			box-sizing: border-box;
			max-height: calc(100dvh - 64px);
			margin-top: 48px;
			overflow-y: auto;
		}
		.content {
			padding-top: 40px;
		}
		.toggle,
		.drop {
			display: none;
		}
	}
	@media (max-width: 1023.98px) {
		nav {
			position: sticky;
			z-index: 10;
			top: 0;
			margin: 0 calc(-1 * var(--site-pad, 16px));
			border-bottom: 1px solid var(--site-border);
			background: var(--site-bg);
		}
		.side,
		.close,
		.drop {
			display: none;
		}
		.toggle {
			align-items: center;
			justify-content: space-between;
			min-height: 44px;
			padding: 0 var(--site-pad, 16px);
			color: var(--site-fg);
			font-weight: 500;
			/* Already in view: takes back the page's scroll-padding-top, or keyboard focus would scroll the page. */
			scroll-margin-top: -100px;
		}
		.open {
			display: flex;
		}
		#on-this-page:target ~ .open {
			display: none;
		}
		#on-this-page:target ~ .close {
			display: flex;
		}
		#on-this-page:target ~ .drop {
			display: block;
		}
		/* While the list is open this covers the page, so a press outside closes it. */
		.close::before {
			position: fixed;
			inset: 0;
			cursor: default;
			content: "";
		}
		.drop {
			position: absolute;
			top: 100%;
			right: 0;
			left: 0;
			box-sizing: border-box;
			max-height: 70dvh;
			padding: 8px var(--site-pad, 16px) 16px;
			overflow-y: auto;
			border-bottom: 1px solid var(--site-border);
			background: var(--site-bg);
		}
		.drop li a {
			min-height: 44px;
			font-size: 1rem;
		}
		.drop .title {
			margin-top: 12px;
			padding-top: 16px;
			border-top: 1px solid var(--site-border);
		}
		/* A chosen section stops below the bar; the header's share is the page's scroll-padding-top. */
		.content :global([id]) {
			scroll-margin-top: 48px;
		}
	}
	/* Where the kit's header stays at the top. */
	@media (max-width: 640px) {
		nav {
			top: 65px;
		}
	}
</style>
