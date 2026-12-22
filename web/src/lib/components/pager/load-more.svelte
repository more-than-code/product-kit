<script lang="ts">
	import { tick } from "svelte";
	import { Button } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * "25 of 57" and a full-width Load more button: the phone's pager, where the list grows by a page
	 * a tap instead of turning pages. The product keeps how many are shown and adds a page on
	 * `onmore`. Once every item shows, the button goes and focus moves to the line, so it is not
	 * lost. `DataTable` uses it below 640 px with `phoneMore`. Every word is a prop.
	 */
	let {
		count,
		shown,
		onmore,
		label,
		text = (shown: number, count: number) => kitText("count_of_total", { count: shown, total: count }),
		class: className,
	}: {
		/** How many items there are in all. */
		count: number;
		/** How many items show now. */
		shown: number;
		/** Show the next page. */
		onmore: () => void;
		/** The button's text. */
		label?: string;
		/** The line above the button, by default "25 of 57". */
		text?: (shown: number, count: number) => string;
		class?: string;
	} = $props();

	let line: HTMLElement | undefined = $state();
	const visible = $derived(Math.min(shown, count));

	async function more() {
		onmore();
		await tick();
		if (shown >= count) line?.focus();
	}
</script>

<div data-slot="load-more" class={cn("flex flex-col items-stretch gap-2 py-2", className)}>
	<span bind:this={line} tabindex="-1" aria-live="polite" class="text-muted-foreground text-center text-sm outline-none" data-slot="load-more-text"
		>{text(visible, count)}</span
	>
	{#if visible < count}
		<Button type="button" variant="outline" class="min-h-11 w-full" onclick={more}>{label ?? kitText("load_more")}</Button>
	{/if}
</div>
