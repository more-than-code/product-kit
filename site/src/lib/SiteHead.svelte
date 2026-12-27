<script lang="ts">
	import type { SiteIdentity } from "./types.js";

	/** One page's title, description, canonical address, language versions and link preview tags. */
	let {
		site,
		title,
		description,
		path,
		alternates = [],
	}: {
		/** What every page shares: keep it once, beside the site's other addresses. */
		site: SiteIdentity;
		title: string;
		description: string;
		/** The page's path, such as `/docs`; the home page is `/`. */
		path: string;
		/** The same page in each language, this one included. Leave out when there is only one. */
		alternates?: readonly { lang: string; path: string }[];
	} = $props();

	const url = $derived(site.origin + path);
	const image = $derived(site.origin + site.image);
</script>

<svelte:head>
	<title>{title}</title>
	<meta name="description" content={description} />
	<link rel="canonical" href={url} />
	{#each alternates as alternate (alternate.lang)}
		<link rel="alternate" hreflang={alternate.lang} href={site.origin + alternate.path} />
	{/each}
	<meta property="og:type" content="website" />
	<meta property="og:site_name" content={site.name} />
	<meta property="og:title" content={title} />
	<meta property="og:description" content={description} />
	<meta property="og:url" content={url} />
	<meta property="og:image" content={image} />
	<meta property="og:image:type" content="image/png" />
	<meta property="og:image:width" content="1200" />
	<meta property="og:image:height" content="630" />
	<meta property="og:image:alt" content={site.imageAlt} />
	<meta name="twitter:card" content="summary_large_image" />
	<meta name="twitter:title" content={title} />
	<meta name="twitter:description" content={description} />
	<meta name="twitter:image" content={image} />
	<meta name="twitter:image:alt" content={site.imageAlt} />
</svelte:head>
