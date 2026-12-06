<script lang="ts" generics="Row">
	import type { Snippet } from "svelte";
	import ArrowDown from "@lucide/svelte/icons/arrow-down";
	import ArrowUp from "@lucide/svelte/icons/arrow-up";
	import ArrowUpDown from "@lucide/svelte/icons/arrow-up-down";
	import * as Table from "../table/index.js";
	import { buttonVariants } from "../button/index.js";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { SHEET_ROW } from "../../phone.js";
	import { cn } from "../../utils.js";
	import { ariaSort, effectiveSort, nextSort, sortRows, stackKinds, type Column, type Sort } from "./data-table.js";

	/**
	 * A sortable table over rows the page already has. The product declares the columns and passes
	 * the rows it wants shown (it filters them itself); the table sorts and renders the cells, with
	 * a `cell` snippet for anything richer than the column's value. Sortable headers are buttons
	 * with `aria-sort`. Below 640 px the rows stack (title first, then "Label value" pairs, the
	 * actions last), the headers are hidden and a Sort button opens a bottom sheet of the sortable
	 * columns. Bind `sort` to keep it outside the table (in the URL, say).
	 */
	let {
		rows,
		columns,
		rowKey,
		label,
		cell,
		sort = $bindable(null),
		defaultSort = null,
		empty,
		emptyFiltered,
		total,
		sortLabel = "Sort",
	}: {
		rows: readonly Row[];
		columns: Column<Row>[];
		rowKey: (row: Row) => string;
		/** The table's accessible name. */
		label: string;
		/** A cell's content; without it the cell shows the column's value as text. */
		cell?: Snippet<[Row, Column<Row>]>;
		/** The chosen sort; null (or a key no sortable column has) uses `defaultSort`. */
		sort?: Sort;
		defaultSort?: Sort;
		/** Shown when there are no rows at all. */
		empty: string;
		/** Shown instead of `empty` when `total` is above 0 and the filters hid every row. */
		emptyFiltered?: string;
		/** How many rows there are before the page's filters. */
		total?: number;
		/** The phone's Sort button and sheet title. */
		sortLabel?: string;
	} = $props();

	const current = $derived(effectiveSort(columns, sort, defaultSort));
	const shown = $derived(sortRows(rows, columns, current));
	const kinds = $derived(stackKinds(columns));
	const sortable = $derived(columns.filter((column) => column.sortable && (column.value || column.compare)));
	const sorted = $derived(sortable.find((column) => column.key === current?.key) ?? null);
	let sortOpen = $state(false);

	function choose(column: Column<Row>) {
		sort = nextSort(column, current);
	}

	function sortName(column: Column<Row>): string {
		return current?.key === column.key ? `Sorted by ${column.label}` : `Sort by ${column.label}`;
	}

	function text(row: Row, column: Column<Row>): string {
		const value = column.value?.(row);
		return value == null ? "" : String(value);
	}

	/** A field with no value: hidden in the stacked layout. Only known when there is no `cell` snippet to decide. */
	function blank(row: Row, column: Column<Row>): boolean {
		return column.value !== undefined && text(row, column).trim() === "";
	}

	const CELL = "max-sm:block max-sm:min-w-0 max-sm:max-w-full max-sm:p-0 max-sm:text-left max-sm:whitespace-normal max-sm:[overflow-wrap:anywhere]";
	const KIND = {
		title: "max-sm:order-first max-sm:basis-full max-sm:text-base max-sm:font-medium",
		field: "max-sm:before:content-[attr(data-label)] max-sm:before:text-muted-foreground max-sm:before:mr-1 max-sm:before:text-xs",
		actions: "max-sm:order-last max-sm:ml-auto",
	};
</script>

{#snippet arrow(dir: "asc" | "desc" | null, cls: string)}
	{#if dir === "asc"}
		<ArrowUp class={cls} aria-hidden="true" data-sort-icon="asc" />
	{:else if dir === "desc"}
		<ArrowDown class={cls} aria-hidden="true" data-sort-icon="desc" />
	{:else}
		<ArrowUpDown class={cn(cls, "text-muted-foreground")} aria-hidden="true" data-sort-icon="none" />
	{/if}
{/snippet}

{#if shown.length === 0}
	<p class="text-muted-foreground text-sm" data-slot="data-table-empty">
		{(total ?? 0) > 0 && emptyFiltered ? emptyFiltered : empty}
	</p>
{:else}
	{#if sortable.length > 0}
		<BottomSheet
			bind:open={sortOpen}
			title={sortLabel}
			triggerClass={cn(buttonVariants({ variant: "outline" }), "mb-1 w-fit max-sm:min-h-11 sm:hidden")}
			triggerLabel={sorted ? `${sortLabel}: ${sorted.label}, ${current?.dir === "asc" ? "ascending" : "descending"}` : sortLabel}
		>
			{#snippet trigger()}
				<ArrowUpDown class="size-3.5" aria-hidden="true" />{sorted ? `${sortLabel}: ${sorted.label}` : sortLabel}
				{#if sorted}{@render arrow(current?.dir ?? null, "size-3.5")}{/if}
			{/snippet}
			{#each sortable as column (column.key)}
				<button
					type="button"
					class={SHEET_ROW}
					aria-label={sortName(column)}
					aria-current={current?.key === column.key ? "true" : undefined}
					onclick={() => {
						choose(column);
						sortOpen = false;
					}}
				>
					<span class="flex size-5 shrink-0 items-center justify-center">
						{#if current?.key === column.key}{@render arrow(current.dir, "text-primary size-5")}{/if}
					</span>
					<span class={cn("min-w-0 break-words", current?.key === column.key && "font-medium")}>{column.label}</span>
				</button>
			{/each}
		</BottomSheet>
	{/if}
	<Table.Root aria-label={label} role="table" class="max-sm:block">
		<Table.Header role="rowgroup" class="max-sm:hidden">
			<Table.Row role="row">
				{#each columns as column (column.key)}
					<Table.Head
						scope="col"
						class={cn(column.numeric && "text-right", column.class)}
						aria-sort={ariaSort(column, current)}
					>
						{#if column.sortable && (column.value || column.compare)}
							<button
								type="button"
								class="hover:text-foreground focus-visible:ring-ring/50 inline-flex items-center gap-1 rounded outline-none focus-visible:ring-2"
								aria-label={column.srLabel ? sortName(column) : undefined}
								onclick={() => choose(column)}
							>
								{#if column.srLabel}<span class="sr-only">{column.label}</span>{:else}{column.label}{/if}
								{@render arrow(current?.key === column.key ? current.dir : null, "size-3.5")}
							</button>
						{:else if column.srLabel}
							<span class="sr-only">{column.label}</span>
						{:else}
							{column.label}
						{/if}
					</Table.Head>
				{/each}
			</Table.Row>
		</Table.Header>
		<Table.Body role="rowgroup" class="max-sm:block">
			{#each shown as row (rowKey(row))}
				<Table.Row role="row" class="max-sm:flex max-sm:flex-wrap max-sm:items-center max-sm:gap-x-4 max-sm:gap-y-1 max-sm:py-3">
					{#each columns as column, index (column.key)}
						{@const kind = kinds[index]}
						<Table.Cell
							role="cell"
							data-stack={kind}
							data-label={kind === "field" ? column.label : undefined}
							class={cn(
								column.numeric && "text-right tabular-nums",
								column.class,
								CELL,
								KIND[kind],
								kind === "field" && blank(row, column) && "max-sm:hidden"
							)}
						>
							{#if cell}{@render cell(row, column)}{:else}{text(row, column)}{/if}
						</Table.Cell>
					{/each}
				</Table.Row>
			{/each}
		</Table.Body>
	</Table.Root>
{/if}
