<script lang="ts">
	import type { Snippet } from "svelte";

	/** A line of text that is a link, or a button that looks like one; 44 px tall below 640 px. */
	let { href, onclick, children }: { href?: string; onclick?: () => void; children: Snippet } = $props();

	const look =
		"inline-flex items-center rounded-sm text-left underline underline-offset-4 hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring max-sm:min-h-11";
</script>

{#if href}
	<a {href} class={look}>{@render children()}</a>
{:else}
	<button type="button" {onclick} class={look}>{@render children()}</button>
{/if}
