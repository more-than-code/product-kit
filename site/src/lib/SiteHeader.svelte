<script lang="ts">
	import type { Snippet } from "svelte";
	import { icons } from "./icons.js";
	import type { SiteHeaderLink, SiteIcon, SiteLanguage, SiteLink } from "./types.js";

	/**
	 * The header of every page, one row: the brand, the page links, GitHub, the languages and Sign in. At
	 * 640 px and below, all but the brand and Sign in are in Menu, and the row stays at the top. Both lists
	 * that open are `<details>`, so nothing here needs JavaScript; where a site runs SvelteKit in the
	 * browser, a chosen link, Escape and a press outside close them too.
	 */
	let {
		name,
		logo,
		text,
		shortText,
		home = "/",
		links,
		github,
		signIn,
		languages = [],
		language,
		onlanguage,
		labels = {},
	}: {
		/** The product's name: what a screen reader calls the brand link. */
		name: string;
		/** The brand's picture, at most 32 px high, with an empty `alt`. */
		logo: Snippet;
		/** The name written beside the picture. Leave it out when the picture holds the name. */
		text?: string;
		/** Written instead of `text` below 360 px. */
		shortText?: string;
		/** The home page in the page's language. */
		home?: string;
		/** The page links, most important first, each with its `icon`. */
		links: readonly SiteHeaderLink[];
		/** The product's public repository, and what a screen reader calls it, such as "Example on GitHub". */
		github?: SiteLink;
		/** Leave it out while the product takes no sign-ins. */
		signIn?: { href: string; label?: string };
		/** Every language of the site, this page's included. */
		languages?: readonly SiteLanguage[];
		/** The `id` of the page's language. */
		language?: string;
		/** Called with the chosen `id`, for a site that switches language in the browser (languages without `href`). */
		onlanguage?: (id: string) => void;
		/** The words in the page's language. */
		labels?: Partial<Record<"main" | "menu" | "language", string>>;
	} = $props();

	const words = $derived({ main: "Main", menu: "Menu", language: "Language", ...labels });
	const current = $derived(languages.find(({ id }) => id === language));

	let menu = $state<HTMLDetailsElement>();
	let switcher = $state<HTMLDetailsElement>();

	function close() {
		if (menu) menu.open = false;
		if (switcher) switcher.open = false;
	}

	function choose(id: string) {
		close();
		onlanguage?.(id);
	}

	function onkeydown(event: KeyboardEvent) {
		if (event.key !== "Escape") return;
		const open = [menu, switcher].find((details) => details?.open);
		if (!open) return;
		const inside = open.contains(document.activeElement);
		open.open = false;
		if (inside) open.querySelector("summary")?.focus();
	}

	function onclick(event: MouseEvent) {
		for (const details of [menu, switcher]) {
			if (details?.open && !details.contains(event.target as Node)) details.open = false;
		}
	}
</script>

<svelte:window {onkeydown} {onclick} />

{#snippet mark()}
	<!-- Octicons mark-github, MIT, Copyright GitHub Inc. -->
	<svg width="22" height="22" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true" focusable="false"><path d="M8 0c4.42 0 8 3.58 8 8a8.013 8.013 0 0 1-5.45 7.59c-.4.08-.55-.17-.55-.38 0-.27.01-1.13.01-2.2 0-.75-.25-1.23-.54-1.48 1.78-.2 3.65-.88 3.65-3.95 0-.88-.31-1.59-.82-2.15.08-.2.36-1.02-.08-2.12 0 0-.67-.22-2.2.82-.64-.18-1.32-.27-2-.27-.68 0-1.36.09-2 .27-1.53-1.03-2.2-.82-2.2-.82-.44 1.1-.16 1.92-.08 2.12-.51.56-.82 1.28-.82 2.15 0 3.06 1.86 3.75 3.64 3.95-.23.2-.44.55-.51 1.07-.46.21-1.61.55-2.33-.66-.15-.24-.6-.83-1.23-.82-.67.01-.27.38.01.53.34.19.73.9.82 1.13.16.45.68 1.31 2.69.94 0 .67.01 1.3.01 1.49 0 .21-.15.45-.55.38A7.995 7.995 0 0 1 0 8c0-4.42 3.58-8 8-8Z" /></svg>
{/snippet}

{#snippet globe()}
	<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="9.5" /><path d="M2.5 12h19M12 2.5c5.4 5.8 5.4 13.2 0 19-5.4-5.8-5.4-13.2 0-19Z" /></svg>
{/snippet}

{#snippet linkIcon(icon: SiteIcon | undefined)}
	{#if icon}<svg class="icon" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={icons[icon]} /></svg>{/if}
{/snippet}

{#snippet languageItems(mark: "row" | "menu")}
	{#each languages as { id, label, href } (id)}
		<li>
			{#if href}
				<a {href} lang={id} hreflang={id} aria-current={id === language ? "page" : undefined} data-site-language={mark} onclick={close}>{label}</a>
			{:else}
				<button type="button" lang={id} aria-current={id === language ? "true" : undefined} data-site-language={mark} onclick={() => choose(id)}>{label}</button>
			{/if}
		</li>
	{/each}
{/snippet}

<header class="kit-site-header" data-site-header>
	<nav aria-label={words.main}>
		<a class="brand" href={home} aria-label={name} data-site-brand>
			{@render logo()}
			{#if text}<span class={["text", shortText && "long"]}>{text}</span>{/if}
			{#if text && shortText}<span class="text short">{shortText}</span>{/if}
		</a>
		<div class="entries">
			{#each links as link (link.href)}
				<a class="link wide" href={link.href} data-site-link={link.label}>{@render linkIcon(link.icon)}{link.label}</a>
			{/each}
			{#if github}
				<a class="link wide" href={github.href} aria-label={github.label} data-site-github="row">{@render mark()}GitHub</a>
			{/if}
			{#if languages.length > 1}
				<details class="languages wide" bind:this={switcher}>
					<summary class="link">
						{@render globe()}
						<span class="hidden">{words.language}</span>
						<span lang={language}>{current?.label}</span>
					</summary>
					<ul role="list">{@render languageItems("row")}</ul>
				</details>
			{/if}
			{#if signIn}
				<a class="button" href={signIn.href} data-site-sign-in>{signIn.label ?? "Sign in"}</a>
			{/if}
			<details class="menu" bind:this={menu}>
				<summary>{words.menu}</summary>
				<div class="panel">
					<ul role="list">
						{#each links as link (link.href)}
							<li><a href={link.href} data-site-menu-link={link.label} onclick={close}>{@render linkIcon(link.icon)}{link.label}</a></li>
						{/each}
						{#if github}
							<li><a href={github.href} aria-label={github.label} data-site-github="menu">{@render mark()}GitHub</a></li>
						{/if}
					</ul>
					{#if languages.length > 1}
						<div class="menu-languages">
							{@render globe()}
							<ul role="list" aria-label={words.language}>{@render languageItems("menu")}</ul>
						</div>
					{/if}
				</div>
			</details>
		</div>
	</nav>
</header>

<style>
	.kit-site-header {
		position: relative;
		z-index: 20;
		border-bottom: 1px solid var(--site-border);
		background: var(--site-bg);
		color: var(--site-fg);
		font-size: var(--site-header-font-size, 1rem);
		line-height: 1.25;
	}
	nav {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		box-sizing: border-box;
		height: 64px;
		max-width: var(--site-width, 1080px);
		margin: 0 auto;
		padding: 0 var(--site-pad, 16px);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		margin: 0;
	}
	summary {
		box-sizing: border-box;
		cursor: pointer;
		list-style: none;
		white-space: nowrap;
	}
	summary::-webkit-details-marker {
		display: none;
	}
	button {
		border: 0;
		background: none;
		cursor: pointer;
		font: inherit;
		text-align: start;
	}
	.brand {
		display: inline-flex;
		align-items: center;
		gap: 10px;
		min-width: 0;
		min-height: 44px;
		color: inherit;
		font-weight: 700;
		text-decoration: none;
	}
	.brand :global(img),
	.brand :global(svg) {
		flex: none;
	}
	.text {
		min-width: 0;
	}
	.short {
		display: none;
	}
	.entries {
		display: flex;
		flex: none;
		align-items: center;
		gap: var(--site-header-gap, 8px);
	}
	.link {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 6px;
		box-sizing: border-box;
		min-width: 44px;
		min-height: 44px;
		padding: 0 8px;
		color: var(--site-muted);
		text-decoration: none;
		white-space: nowrap;
	}
	.link:hover {
		color: var(--site-fg);
	}
	.languages {
		position: relative;
	}
	/* While a list is open this covers the page, so a press outside closes it without JavaScript. */
	details[open] > summary::before {
		position: fixed;
		z-index: 1;
		inset: 0;
		cursor: default;
		content: "";
	}
	.languages ul,
	.panel {
		position: absolute;
		z-index: 2;
		top: 100%;
		background: var(--site-bg);
	}
	.languages ul {
		right: 0;
		min-width: 100%;
		width: max-content;
		padding: 4px 0;
		border: 1px solid var(--site-border);
		border-radius: min(var(--site-radius, 8px), 12px);
	}
	.languages li > * {
		display: flex;
		align-items: center;
		box-sizing: border-box;
		width: 100%;
		min-height: 44px;
		padding: 0 16px;
		color: var(--site-fg);
		text-decoration: none;
	}
	.languages li > :hover {
		text-decoration: underline;
	}
	[aria-current] {
		font-weight: 700;
	}
	.button {
		display: inline-flex;
		flex: none;
		align-items: center;
		box-sizing: border-box;
		min-height: 44px;
		padding: 0 16px;
		border-radius: var(--site-radius, 8px);
		background: var(--site-primary);
		color: var(--site-on-primary);
		font-weight: var(--site-button-weight, 600);
		text-decoration: none;
		white-space: nowrap;
	}
	.button:hover {
		background: color-mix(in srgb, var(--site-primary) 88%, var(--site-fg));
	}
	.menu {
		display: none;
	}
	.menu summary {
		display: flex;
		align-items: center;
		min-width: 44px;
		min-height: 44px;
		padding: 0 12px;
		border: var(--site-menu-border, 0);
		border-radius: var(--site-radius, 8px);
		font-weight: var(--site-menu-weight, 600);
	}
	.panel {
		right: 0;
		left: 0;
		box-sizing: border-box;
		max-height: calc(100dvh - 65px);
		padding: 8px var(--site-pad, 16px);
		overflow-y: auto;
		border-bottom: 1px solid var(--site-border);
	}
	.panel li + li,
	.menu-languages {
		border-top: var(--site-menu-divider, 1px solid var(--site-border));
	}
	.panel li > * {
		display: flex;
		align-items: center;
		gap: 8px;
		box-sizing: border-box;
		width: 100%;
		min-height: 48px;
		padding: 0;
		color: var(--site-fg);
		font-size: 1rem;
		text-decoration: none;
	}
	/* As wide as the GitHub mark, so the words under each other line up. */
	.panel :is(.icon, .menu-languages > svg) {
		flex: none;
		margin: 0 2px;
	}
	.menu-languages {
		display: flex;
		gap: 8px;
	}
	.menu-languages > svg {
		height: 48px;
	}
	.menu-languages ul {
		display: flex;
		flex-wrap: wrap;
		gap: 0 24px;
	}
	.menu-languages li + li {
		border-top: 0;
	}
	.hidden {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
	/* Too narrow for the icons beside the longer languages' words. */
	@media (max-width: 799px) {
		.link .icon {
			display: none;
		}
	}
	@media (max-width: 640px) {
		.kit-site-header {
			position: sticky;
			top: 0;
		}
		.wide {
			display: none;
		}
		.menu {
			display: block;
		}
	}
	@media (max-width: 359px) {
		nav,
		.entries {
			gap: 6px;
		}
		.button {
			padding: 0 12px;
		}
		.menu summary {
			padding: 0 10px;
		}
		.long {
			display: none;
		}
		.short {
			display: inline;
		}
	}
</style>
