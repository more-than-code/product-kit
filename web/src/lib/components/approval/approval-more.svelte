<script lang="ts">
	import type { Snippet } from "svelte";
	import { getApprovalView } from "./view.svelte.js";

	/**
	 * What a product adds to a decision that the person can do without, such as when the link ends: it shows
	 * only after "Show everything" (README, "Compact by default"). Never put a warning, a change or what the
	 * decision still needs in it. Outside a card and `ApprovalView` it always shows.
	 */
	let { children }: { children: Snippet } = $props();

	const view = getApprovalView();
</script>

{#if !view?.compact}{@render children()}{/if}
