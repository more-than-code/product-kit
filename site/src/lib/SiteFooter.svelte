<script lang="ts">
	import type { Snippet } from "svelte";
	import type { SisterProduct, SiteLink } from "./types.js";

	/**
	 * The footer of every page: one order and one set of labels on every site. Docs, the site's own extra
	 * links, the guide for AI agents, the legal pages, the site's source, the contact email, and the date
	 * the published content last changed.
	 */
	let {
		docs = "/docs",
		llms = "/llms.txt",
		privacy,
		terms,
		source,
		email,
		extra = [],
		family = [],
		updated,
		locale = "en-GB",
		labels = {},
		children,
	}: {
		/** The Docs page; null when there is none. */
		docs?: string | null;
		/** The guide for AI agents; null when there is none. */
		llms?: string | null;
		privacy?: string | null;
		terms?: string | null;
		/** This site's own public repository; leave it out when the repository is private. */
		source?: string | null;
		/** The product's contact address. */
		email: string;
		/** Links only this site has, after Docs. */
		extra?: readonly SiteLink[];
		/** The sister products, under the links. None by default. */
		family?: readonly SisterProduct[];
		/** The day the published content last changed, as `siteUpdated()` gives it: YYYY-MM-DD. */
		updated: string;
		/** How the date is written, such as `zh-CN`. */
		locale?: string;
		/** The words in the page's language. */
		labels?: Partial<Record<"site" | "docs" | "llms" | "privacy" | "terms" | "source" | "updated" | "family", string>>;
		/** A line only this site has, such as a licence, under the links. */
		children?: Snippet;
	} = $props();

	const words = $derived({
		site: "Site",
		docs: "Docs",
		llms: "For AI agents (llms.txt)",
		privacy: "Privacy",
		terms: "Terms",
		source: "Site source",
		updated: "Updated",
		family: "More from the family",
		...labels,
	});
	const day = $derived(updated.slice(0, 10));
	const date = $derived(
		new Intl.DateTimeFormat(locale, { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" }).format(new Date(`${day}T00:00:00Z`)),
	);
</script>

<footer class="kit-site-footer" data-site-footer>
	<div class="inner">
		<div class="row">
			<nav aria-label={words.site}>
				{#if docs}<a href={docs} data-site-footer-link="docs">{words.docs}</a>{/if}
				{#each extra as link (link.href)}<a href={link.href} data-site-footer-link="extra">{link.label}</a>{/each}
				{#if llms}<a href={llms} data-site-footer-link="llms">{words.llms}</a>{/if}
				{#if privacy}<a href={privacy} data-site-footer-link="privacy">{words.privacy}</a>{/if}
				{#if terms}<a href={terms} data-site-footer-link="terms">{words.terms}</a>{/if}
				{#if source}<a href={source} data-site-footer-link="source">{words.source}</a>{/if}
				<a href="mailto:{email}" data-site-footer-link="email">{email}</a>
			</nav>
			<p class="updated">{words.updated}&nbsp;<time datetime={day} data-site-updated>{date}</time></p>
		</div>
		{#if children}<div class="own">{@render children()}</div>{/if}
		{#if family.length > 0}
			<div class="family">
				<h2>{words.family}</h2>
				<ul role="list">
					{#each family as product (product.href)}
						<li><a href={product.href}>{product.name}</a>{#if product.line}<span>{product.line}</span>{/if}</li>
					{/each}
				</ul>
			</div>
		{/if}
	</div>
</footer>

<style>
	.kit-site-footer {
		border-top: 1px solid var(--site-border);
		background: var(--site-footer-bg, var(--site-bg));
		color: var(--site-muted);
		font-size: 0.875rem;
		line-height: 1.5;
	}
	/* Room for SiteChat's button under the last line. */
	:global(body:has([data-site-chat])) .kit-site-footer {
		padding-bottom: calc(48px + max(16px, env(safe-area-inset-bottom)));
	}
	@media (scripting: none) {
		:global(body:has([data-site-chat])) .kit-site-footer {
			padding-bottom: 0;
		}
	}
	.inner {
		box-sizing: border-box;
		max-width: var(--site-width, 1080px);
		margin: 0 auto;
		padding: 12px var(--site-pad, 16px);
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0 24px;
	}
	nav {
		display: flex;
		flex-wrap: wrap;
		gap: 0 20px;
		min-width: 0;
	}
	a {
		display: inline-flex;
		align-items: center;
		min-height: 44px;
		color: inherit;
		overflow-wrap: anywhere;
		text-decoration: underline;
		text-underline-offset: 3px;
	}
	a:hover {
		color: var(--site-fg);
	}
	.updated {
		display: inline-flex;
		align-items: center;
		min-height: 44px;
		margin: 0;
	}
	.own {
		padding: 4px 0 8px;
	}
	.family {
		padding-bottom: 8px;
	}
	h2 {
		margin: 8px 0 0;
		color: var(--site-fg);
		font-size: inherit;
		font-weight: 600;
		line-height: inherit;
	}
	ul {
		display: flex;
		flex-wrap: wrap;
		gap: 0 32px;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	/* A line that wraps keeps its rows close: the link's 44 px reach over the row instead of making it high. */
	li {
		margin: 0;
		padding: 12px 0;
	}
	li a {
		display: inline;
		padding: 14px 0;
	}
	li span {
		margin-left: 8px;
	}
	@media (max-width: 640px) {
		a {
			min-width: 44px;
		}
	}
</style>
