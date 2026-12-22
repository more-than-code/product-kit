<script lang="ts">
	import type { Snippet } from "svelte";
	import SlidersHorizontal from "@lucide/svelte/icons/sliders-horizontal";
	import XIcon from "@lucide/svelte/icons/x";
	import { Button, buttonVariants } from "../button/index.js";
	import { Input } from "../input/index.js";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { phone } from "../../phone.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The search and filter row of a list page. A search box that filters as you type, optional
	 * toggle buttons beside it, and the product's own filter fields: in one wrapping row at 640 px
	 * and wider, behind a "Filters (n)" button that opens a bottom sheet below. Then the result
	 * count ("12 of 40", a live status) and "Clear filters". The product keeps the values (in the
	 * URL with `urlFilters`, say), matches its rows and passes the counts.
	 */
	let {
		query = $bindable(""),
		searchLabel,
		placeholder,
		toggles,
		fields,
		changed = 0,
		count,
		total,
		countLabel = (n: number, m: number) => kitText("count_of_total", { count: n, total: m }),
		active = false,
		onclear,
		clearLabel,
		sheetLabel,
		applyLabel = (n: number) => kitText("show_count", { count: n }),
	}: {
		/** The search text. */
		query?: string;
		/** The search box's accessible name. */
		searchLabel: string;
		placeholder?: string;
		/** Toggle buttons beside the search box (kit `Toggle`, which sets `aria-pressed`). */
		toggles?: Snippet;
		/** The product's labelled filter fields. */
		fields?: Snippet;
		/** How many fields differ from their default; shown on the phone's sheet button. */
		changed?: number;
		/** Rows shown after the filters. */
		count: number;
		/** Rows before the filters. */
		total: number;
		countLabel?: (count: number, total: number) => string;
		/** Any filter or search is set: shows the Clear button. */
		active?: boolean;
		onclear?: () => void;
		clearLabel?: string;
		/** The phone's button and sheet title. */
		sheetLabel?: string;
		/** The sheet's primary button, which closes it. */
		applyLabel?: (count: number) => string;
	} = $props();

	const sheetText = $derived(sheetLabel ?? kitText("filters"));
	let sheetOpen = $state(false);
	let input = $state<HTMLInputElement | null>(null);
</script>

<search class="flex min-w-0 flex-col gap-3" data-slot="filter-bar">
	<div class="flex min-w-0 items-center gap-2">
		<div class="relative min-w-0 flex-1">
			<Input
				bind:ref={input}
				bind:value={query}
				type="search"
				autocomplete="off"
				aria-label={searchLabel}
				placeholder={placeholder ?? searchLabel}
				class="pr-9 max-sm:min-h-11 max-sm:text-base [&::-webkit-search-cancel-button]:hidden"
			/>
			{#if query}
				<Button
					variant="ghost"
					size="icon-sm"
					class="absolute top-1/2 right-0.5 -translate-y-1/2 max-sm:size-10 max-sm:min-h-10 max-sm:min-w-10"
					aria-label={kitText("clear_search")}
					onclick={() => {
						query = "";
						input?.focus();
					}}
				>
					<XIcon />
				</Button>
			{/if}
		</div>
		{@render toggles?.()}
	</div>
	{#if fields}
		{#if phone.current}
			<BottomSheet
				bind:open={sheetOpen}
				title={sheetText}
				triggerClass={cn(buttonVariants({ variant: "outline" }), "min-h-11 w-fit")}
				triggerLabel={changed > 0 ? kitText("filters_changed", { label: sheetText, count: changed }) : sheetText}
			>
				{#snippet trigger()}
					<SlidersHorizontal aria-hidden="true" />{sheetText}{changed > 0 ? ` (${changed})` : ""}
				{/snippet}
				<div class="flex flex-col gap-4 px-2 pt-1">
					{@render fields()}
					<Button class="min-h-11 w-full" onclick={() => (sheetOpen = false)}>{applyLabel(count)}</Button>
				</div>
			</BottomSheet>
		{:else}
			<div class="flex min-w-0 flex-wrap items-end gap-3">
				{@render fields()}
			</div>
		{/if}
	{/if}
	<div class="flex min-h-8 flex-wrap items-center justify-between gap-2">
		<p role="status" class="text-muted-foreground text-sm">{countLabel(count, total)}</p>
		{#if active && onclear}
			<Button variant="ghost" size="sm" class="max-sm:min-h-11" onclick={onclear}>{clearLabel ?? kitText("clear_filters")}</Button>
		{/if}
	</div>
</search>
