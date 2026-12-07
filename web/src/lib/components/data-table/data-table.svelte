<script lang="ts" generics="Row">
	import { untrack, type Snippet } from "svelte";
	import ArrowDown from "@lucide/svelte/icons/arrow-down";
	import ArrowUp from "@lucide/svelte/icons/arrow-up";
	import ArrowUpDown from "@lucide/svelte/icons/arrow-up-down";
	import ChevronLeft from "@lucide/svelte/icons/chevron-left";
	import ChevronRight from "@lucide/svelte/icons/chevron-right";
	import * as Table from "../table/index.js";
	import * as Select from "../select/index.js";
	import { Button, buttonVariants } from "../button/index.js";
	import { Checkbox } from "../checkbox/index.js";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { SHEET_ROW } from "../../phone.js";
	import { cn } from "../../utils.js";
	import {
		ariaSort,
		effectiveSort,
		nextSort,
		pageRows,
		pageState,
		rangeLabel,
		setPage,
		sortRows,
		stackKinds,
		toggleKey,
		type Column,
		type Sort,
	} from "./data-table.js";

	/**
	 * A sortable table over rows the page already has. The product declares the columns and passes
	 * the rows it wants shown (it filters them itself); the table sorts and renders the cells, with
	 * a `cell` snippet for anything richer than the column's value. Sortable headers are buttons
	 * with `aria-sort`. Below 640 px the rows stack (title first, then "Label value" pairs, the
	 * actions last), the headers are hidden and a Sort button opens a bottom sheet of the sortable
	 * columns. Bind `sort` to keep it outside the table (in the URL, say).
	 *
	 * Optional, from Defect Drainer: paging (`pageSize`, with `pageSizes` for a "Rows per page"
	 * choice; the pager hides while every row fits on the smallest page), selection by row key
	 * (`selectable`, bind `selected`; the header checkbox covers the page) and row click
	 * (`onrowclick`; Enter and Space open the row too, a click in an `interactive` column does not).
	 * `stack={false}` keeps the table layout below 640 px, for a table that hides columns itself.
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
		pageSize = $bindable(),
		pageSizes,
		page = $bindable(1),
		selectable = false,
		selected = $bindable(new Set<string>()),
		onrowclick,
		rowLabel,
		activeKey = null,
		stack = true,
		resetOn,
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
		/** Shown when there are no rows at all: text, or a snippet (text with a link or a button). */
		empty: string | Snippet;
		/** Shown instead of `empty` when `total` is above 0 and the filters hid every row. */
		emptyFiltered?: string;
		/** How many rows there are before the page's filters. */
		total?: number;
		/** The phone's Sort button and sheet title. */
		sortLabel?: string;
		/** Rows a page. Absent (and no `pageSizes`): every row shows, with no pager. */
		pageSize?: number;
		/** The choices of "Rows per page"; `pageSize` defaults to the first. */
		pageSizes?: readonly number[];
		/**
		 * The page shown, from 1. Back to 1 when the sort, the page size or `resetOn` changes; kept
		 * when only the rows change. Shown clamped into range; the bound value is not rewritten.
		 */
		page?: number;
		/** A checkbox on each row and in the header. */
		selectable?: boolean;
		/** The selected rows' keys; kept across pages, sorts and filters. */
		selected?: Set<string>;
		/** Makes each row open something (a detail sheet, a page). */
		onrowclick?: (row: Row) => void;
		/** A clickable row's accessible name; default its key. */
		rowLabel?: (row: Row) => string;
		/** The key of the row whose detail is open; that row is highlighted. */
		activeKey?: string | null;
		/** Default true: rows stack below 640 px. */
		stack?: boolean;
		/** What the page's search and filters are made of (`[query, status]`): a new value starts again at page 1. */
		resetOn?: unknown;
	} = $props();

	const current = $derived(effectiveSort(columns, sort, defaultSort));
	const sortedRows = $derived(sortRows(rows, columns, current));
	const size = $derived(pageSize ?? pageSizes?.[0]);
	const paged = $derived(size ? pageRows(sortedRows, page, size) : { rows: sortedRows, page: 1, pages: 1 });
	const shown = $derived(paged.rows);
	const pageKeys = $derived(shown.map(rowKey));
	const headerState = $derived(pageState(selected, pageKeys));
	const smallest = $derived(Math.min(...(pageSizes?.length ? pageSizes : [size ?? Infinity])));
	const showPager = $derived(size !== undefined && sortedRows.length > smallest);

	// Back to page 1 on a new sort, a new page size or a new `resetOn` (the page's search and
	// filters): a different list. New rows alone (a refresh) keep the page, clamped into range,
	// and a page already in the URL is kept on the first render.
	function signature(value: unknown): string {
		try {
			return JSON.stringify(value) ?? "";
		} catch {
			return String(value);
		}
	}
	let seen: string | undefined;
	$effect.pre(() => {
		const next = `${current?.key ?? ""}:${current?.dir ?? ""}:${size ?? ""}\u0000${signature(resetOn)}`;
		if (seen !== undefined && next !== seen && untrack(() => page) !== 1) untrack(() => (page = 1));
		seen = next;
	});

	function open(event: KeyboardEvent, row: Row) {
		if (event.target !== event.currentTarget || (event.key !== "Enter" && event.key !== " ")) return;
		event.preventDefault();
		onrowclick?.(row);
	}

	function choosePageSize(value: string) {
		const next = Number(value);
		if (!Number.isFinite(next) || next <= 0) return;
		pageSize = next;
		page = 1;
	}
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
	<div class="text-muted-foreground text-sm" data-slot="data-table-empty">
		{#if (total ?? 0) > 0 && emptyFiltered}
			{emptyFiltered}
		{:else if typeof empty === "string"}
			{empty}
		{:else}
			{@render empty()}
		{/if}
	</div>
{:else}
	{#if stack && (sortable.length > 0 || selectable)}
		<div class="flex flex-wrap items-center gap-3 sm:hidden">
			{#if selectable}
				<label class="text-muted-foreground flex min-h-11 items-center gap-2 text-sm">
					<Checkbox
						checked={headerState === "all"}
						indeterminate={headerState === "some"}
						onCheckedChange={(value) => (selected = setPage(selected, pageKeys, value === true))}
					/>
					Select page
				</label>
			{/if}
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
		</div>
	{/if}
	<Table.Root aria-label={label} role="table" class={cn(stack && "max-sm:block")}>
		<Table.Header role="rowgroup" class={cn(stack && "max-sm:hidden")}>
			<Table.Row role="row">
				{#if selectable}
					<Table.Head scope="col" class="w-10">
						<Checkbox
							aria-label="Select all rows on this page"
							checked={headerState === "all"}
							indeterminate={headerState === "some"}
							onCheckedChange={(value) => (selected = setPage(selected, pageKeys, value === true))}
						/>
					</Table.Head>
				{/if}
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
		<Table.Body role="rowgroup" class={cn(stack && "max-sm:block")}>
			{#each shown as row (rowKey(row))}
				{@const key = rowKey(row)}
				<Table.Row
					role="row"
					data-state={selectable && selected.has(key) ? "selected" : undefined}
					data-active={activeKey === key ? "" : undefined}
					aria-current={activeKey === key ? "true" : undefined}
					tabindex={onrowclick ? 0 : undefined}
					aria-label={onrowclick ? (rowLabel?.(row) ?? key) : undefined}
					onclick={onrowclick ? () => onrowclick(row) : undefined}
					onkeydown={onrowclick ? (event: KeyboardEvent) => open(event, row) : undefined}
					class={cn(
						onrowclick && "focus-visible:outline-ring cursor-pointer focus-visible:outline-2 focus-visible:-outline-offset-2",
						activeKey === key && "bg-accent hover:bg-accent",
						stack && "max-sm:flex max-sm:flex-wrap max-sm:items-center max-sm:gap-x-4 max-sm:gap-y-1 max-sm:py-3",
						stack && selectable && "max-sm:relative max-sm:pl-12"
					)}
				>
					{#if selectable}
						<Table.Cell
							role="cell"
							class={cn("w-10", stack && "max-sm:absolute max-sm:top-1 max-sm:left-0 max-sm:p-0")}
							onclick={(event: MouseEvent) => event.stopPropagation()}
						>
							<!-- 44 px to tap on a phone; the label passes its clicks to the checkbox. -->
							<label class={cn("flex items-center", stack && "max-sm:size-11 max-sm:justify-center")}>
								<Checkbox
									aria-label={`Select ${rowLabel?.(row) ?? key}`}
									checked={selected.has(key)}
									onCheckedChange={() => (selected = toggleKey(selected, key))}
								/>
							</label>
						</Table.Cell>
					{/if}
					{#each columns as column, index (column.key)}
						{@const kind = kinds[index]}
						<Table.Cell
							role="cell"
							data-stack={stack ? kind : undefined}
							data-label={stack && kind === "field" ? column.label : undefined}
							onclick={column.interactive ? (event: MouseEvent) => event.stopPropagation() : undefined}
							class={cn(
								column.numeric && "text-right tabular-nums",
								column.class,
								column.interactive && onrowclick && "cursor-default",
								stack && CELL,
								stack && KIND[kind],
								stack && kind === "field" && blank(row, column) && "max-sm:hidden"
							)}
						>
							{#if cell}{@render cell(row, column)}{:else}{text(row, column)}{/if}
						</Table.Cell>
					{/each}
				</Table.Row>
			{/each}
		</Table.Body>
	</Table.Root>
	{#if showPager || (selectable && selected.size > 0)}
		<div class="text-muted-foreground flex flex-wrap items-center justify-end gap-x-3 gap-y-1 py-2 text-sm" data-slot="data-table-pager">
			{#if selectable && selected.size > 0}
				<span class="mr-auto" aria-live="polite">{selected.size} selected</span>
			{/if}
			{#if showPager && size !== undefined}
				{#if pageSizes?.length}
					<span>Rows per page</span>
					<Select.Root type="single" value={String(size)} onValueChange={choosePageSize}>
						<Select.Trigger size="sm" class="w-18 max-sm:min-h-11" aria-label="Rows per page">{size}</Select.Trigger>
						<Select.Content>
							{#each pageSizes as choice (choice)}
								<Select.Item value={String(choice)} label={String(choice)}>{choice}</Select.Item>
							{/each}
						</Select.Content>
					</Select.Root>
				{/if}
				<span aria-live="polite" data-slot="data-table-range">{rangeLabel(sortedRows.length, paged.page, size)}</span>
				<Button
					variant="ghost"
					size="icon-sm"
					class="max-sm:size-11"
					aria-label="Previous page"
					disabled={paged.page <= 1}
					onclick={() => (page = paged.page - 1)}
				>
					<ChevronLeft />
				</Button>
				<Button
					variant="ghost"
					size="icon-sm"
					class="max-sm:size-11"
					aria-label="Next page"
					disabled={paged.page >= paged.pages}
					onclick={() => (page = paged.page + 1)}
				>
					<ChevronRight />
				</Button>
			{/if}
		</div>
	{/if}
{/if}
