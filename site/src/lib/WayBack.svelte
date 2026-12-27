<script lang="ts">
	/**
	 * The way back from a page that sits under another page: one line above the page's title, naming the
	 * page it leads to. `site-check` wants it on every page whose address has a parent, except inside
	 * `DocsNav`: its bar lists the docs pages on one level, so leave the way back out there.
	 */
	let {
		href,
		label,
		navLabel = "Back",
	}: {
		/** The parent page, such as `/docs`. */
		href: string;
		/** The parent page's name, as the header or its title says it. */
		label: string;
		/** What the line is, for a screen reader, in the page's language. */
		navLabel?: string;
	} = $props();
</script>

<nav class="kit-way-back" aria-label={navLabel}>
	<a {href} data-site-way-back
		><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m15 18-6-6 6-6" /></svg>{label}</a
	>
</nav>

<style>
	a {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		min-width: 44px;
		min-height: 44px;
		color: var(--site-muted);
		font-size: 0.875rem;
		text-decoration: none;
	}
	a:hover {
		color: var(--site-fg);
		text-decoration: underline;
	}
	/* The arrow's own blank side, so its point lines up with the title below. */
	svg {
		flex: none;
		margin-left: -5px;
	}
</style>
