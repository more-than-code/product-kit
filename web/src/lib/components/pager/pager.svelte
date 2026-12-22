<script lang="ts" module>
	export type PagerRange = { page: number; pages: number; from: number; to: number; count: number };
</script>

<script lang="ts">
	import ChevronLeft from "@lucide/svelte/icons/chevron-left";
	import ChevronRight from "@lucide/svelte/icons/chevron-right";
	import * as Select from "../select/index.js";
	import { Button } from "../button/index.js";
	import { pageCount } from "../data-table/data-table.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * Previous and next page controls, the range shown ("21–40 of 57") and an optional "Rows per
	 * page" choice: `DataTable`'s pager, for lists that are not a table. Pages count from 1 and the
	 * page shown is `page` clamped into range. With `href`, previous and next are links to the
	 * pages a server renders (Tutored's practice pages), and `page` is only read. Every word is a
	 * prop with an English default.
	 */
	let {
		count,
		page = $bindable(1),
		pageSize = $bindable(25),
		pageSizes,
		href,
		rowsPerPageLabel,
		previousLabel,
		nextLabel,
		rangeText = (r: PagerRange) => (r.count > 0 ? kitText("range", { from: r.from, to: r.to, count: r.count }) : kitText("range_empty")),
		class: className,
	}: {
		/** How many rows (or items) there are in all. */
		count: number;
		/** The page shown, from 1. */
		page?: number;
		/** Rows a page. A new choice from `pageSizes` goes back to page 1. */
		pageSize?: number;
		/** The choices of "Rows per page"; absent, there is no choice. */
		pageSizes?: readonly number[];
		/** A page's address: previous and next become links. */
		href?: (page: number) => string;
		rowsPerPageLabel?: string;
		previousLabel?: string;
		nextLabel?: string;
		/** The range text, by default "21–40 of 57", as `rangeLabel` writes it. */
		rangeText?: (range: PagerRange) => string;
		class?: string;
	} = $props();

	const rowsText = $derived(rowsPerPageLabel ?? kitText("rows_per_page"));
	const size = $derived(Math.max(1, pageSize));
	const pages = $derived(pageCount(count, size));
	const shown = $derived(Math.min(Math.max(1, Math.floor(page) || 1), pages));
	const range = $derived<PagerRange>({
		page: shown,
		pages,
		from: count > 0 ? (shown - 1) * size + 1 : 0,
		to: Math.min(count, shown * size),
		count,
	});

	function choosePageSize(value: string) {
		const next = Number(value);
		if (!Number.isFinite(next) || next <= 0) return;
		pageSize = next;
		page = 1;
	}

	function go(to: number) {
		if (!href) page = to;
	}
</script>

<div
	data-slot="pager"
	class={cn("text-muted-foreground flex flex-wrap items-center justify-end gap-x-3 gap-y-1 py-2 text-sm", className)}
>
	{#if pageSizes?.length}
		<span>{rowsText}</span>
		<Select.Root type="single" value={String(size)} onValueChange={choosePageSize}>
			<Select.Trigger size="sm" class="w-18 max-sm:min-h-11" aria-label={rowsText}>{size}</Select.Trigger>
			<Select.Content>
				{#each pageSizes as choice (choice)}
					<Select.Item value={String(choice)} label={String(choice)}>{choice}</Select.Item>
				{/each}
			</Select.Content>
		</Select.Root>
	{/if}
	<span aria-live="polite" data-slot="pager-range">{rangeText(range)}</span>
	<Button
		variant="ghost"
		size="icon-sm"
		aria-label={previousLabel ?? kitText("previous_page")}
		disabled={shown <= 1}
		href={href && shown > 1 ? href(shown - 1) : undefined}
		onclick={() => go(shown - 1)}
	>
		<ChevronLeft />
	</Button>
	<Button
		variant="ghost"
		size="icon-sm"
		aria-label={nextLabel ?? kitText("next_page")}
		disabled={shown >= pages}
		href={href && shown < pages ? href(shown + 1) : undefined}
		onclick={() => go(shown + 1)}
	>
		<ChevronRight />
	</Button>
</div>
