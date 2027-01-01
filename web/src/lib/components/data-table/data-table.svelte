<script lang="ts" generics="Row">
	import { tick, untrack, type Snippet } from "svelte";
	import ArrowDown from "@lucide/svelte/icons/arrow-down";
	import ArrowUp from "@lucide/svelte/icons/arrow-up";
	import ArrowUpDown from "@lucide/svelte/icons/arrow-up-down";
	import ChevronRight from "@lucide/svelte/icons/chevron-right";
	import * as Table from "../table/index.js";
	import { LoadMore, Pager } from "../pager/index.js";
	import { Button, buttonVariants } from "../button/index.js";
	import { Checkbox } from "../checkbox/index.js";
	import { ColumnTips, HelpTip } from "../help-tip/index.js";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { phone, SHEET_ROW } from "../../phone.js";
	import { cn } from "../../utils.js";
	import {
		ariaSort,
		detailSpans,
		effectiveSort,
		firstRows,
		nextSort,
		pageRows,
		pageState,
		rowClickToggles,
		setPage,
		sortRows,
		stackKinds,
		toggleKey,
		type Column,
		type Sort,
	} from "./data-table.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * A sortable table over rows the page already has. The product declares the columns and passes
	 * the rows it wants shown (it filters them itself); the table sorts and renders the cells, with
	 * a `cell` snippet for anything richer than the column's value. Sortable headers are buttons
	 * with `aria-sort`. Below 640 px the rows stack (title first, then "Label value" pairs, the
	 * actions last), the headers are hidden and a Sort button opens a bottom sheet of the sortable
	 * columns. Bind `sort` to keep it outside the table (in the URL, say). A column's `tip` explains
	 * it behind a help icon beside its heading, and behind one button above the stacked rows.
	 *
	 * Optional: paging (`pageSize`, with `pageSizes` for a "Rows per page"
	 * choice; the pager hides while every row fits on the smallest page), selection by row key
	 * (`selectable`, bind `selected`; the header checkbox covers the page) and row click
	 * (`onrowclick`; Enter and Space open the row too, a click in an `interactive` column does not).
	 * `stack={false}` keeps the table layout below 640 px, for a table that hides columns itself;
	 * the Sort button still shows there, listing the columns hidden below 640 px too.
	 *
	 * Optional: `phoneMore` swaps the pager below 640 px for "25 of 57"
	 * and a full-width Load more button (`LoadMore`) that grows the list by a page a tap. It starts
	 * again at one page when `page` would go back to 1; wide screens keep the pager.
	 *
	 * Optional: a short list at every width (`limit`): the first few rows in the table's order, then
	 * a button that opens the whole list in place, with its pager if it has one, on the page that `page`
	 * names. `keep` names rows that the short list shows even when they are not among the first, such as
	 * one still running. Once opened the
	 * list stays open, also when its rows, sort or filters change.
	 *
	 * Optional: a detail row under a row (`detail`). A leading arrow
	 * button toggles it (`aria-expanded`, `aria-controls`), and so does a click on the row's
	 * background when there is no `onrowclick`. The detail row stays in the page, `hidden`, while
	 * closed, and its snippet renders only while open. Bind `expanded` (row keys), or pass
	 * `ontoggle` to keep the open rows yourself. Detail rows are not counted by the pager.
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
		sortLabel,
		pageSize = $bindable(),
		pageSizes,
		page = $bindable(1),
		selectable = false,
		selected = $bindable(new Set<string>()),
		onrowclick,
		rowLabel,
		rowOpenLabel,
		activeKey = null,
		stack = true,
		resetOn,
		detail,
		expanded = $bindable(new Set<string>()),
		ontoggle,
		expandable,
		expandLabel,
		phoneMore = false,
		moreLabel,
		moreText,
		limit,
		keep,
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
		/** The row's name, in its checkbox's ("Select …") and arrow's ("Details of …") names too; default its key. */
		rowLabel?: (row: Row) => string;
		/** A clickable row's own accessible name (`onrowclick`), such as "Open DEF-1"; default `rowLabel`. */
		rowOpenLabel?: (row: Row) => string;
		/** The key of the row whose detail is open; that row is highlighted. */
		activeKey?: string | null;
		/** Default true: rows stack below 640 px. False keeps the table there, with the Sort button above it. */
		stack?: boolean;
		/** What the page's search and filters are made of (`[query, status]`): a new value starts again at page 1. */
		resetOn?: unknown;
		/** A row's detail, shown in a full-width row under it while the row is expanded. */
		detail?: Snippet<[Row]>;
		/** The expanded rows' keys; kept across pages, sorts and filters. */
		expanded?: Set<string>;
		/** Called on each toggle. When given, the table leaves `expanded` to the page: it only asks. */
		ontoggle?: (row: Row, open: boolean) => void;
		/** Which rows have a detail; default every row. The others show no arrow. */
		expandable?: (row: Row) => boolean;
		/** The arrow's accessible name; default "Details of" and the row's label or key. */
		expandLabel?: (row: Row) => string;
		/** Below 640 px with paging: Load more in place of the pager. */
		phoneMore?: boolean;
		/** The Load more button's text; default "Load more". */
		moreLabel?: string;
		/** The line above Load more; default "25 of 57". */
		moreText?: (shown: number, count: number) => string;
		/** How many rows show before the button that opens the whole list, from 1. Absent: no short list. */
		limit?: number;
		/** Rows the short list shows too, in their place in the order. Once the list is open they page like the rest. */
		keep?: (row: Row) => boolean;
	} = $props();

	const uid = $props.id();
	const spans = $derived(detailSpans(columns));
	/** Cells before the columns: the checkbox and the arrow. */
	const leading = $derived((selectable ? 1 : 0) + (detail ? 1 : 0));

	function canExpand(row: Row): boolean {
		return detail !== undefined && (expandable?.(row) ?? true);
	}

	function toggle(row: Row) {
		const key = rowKey(row);
		const open = !expanded.has(key);
		if (ontoggle) ontoggle(row, open);
		else expanded = toggleKey(expanded, key);
	}

	function rowClick(event: MouseEvent, row: Row) {
		if (!canExpand(row)) return;
		const selection = typeof window === "undefined" ? null : window.getSelection();
		if (rowClickToggles(event.target as Element | null, selection)) toggle(row);
	}

	const current = $derived(effectiveSort(columns, sort, defaultSort));
	const sortedRows = $derived(sortRows(rows, columns, current));
	const size = $derived(pageSize ?? pageSizes?.[0]);
	const paged = $derived(size ? pageRows(sortedRows, page, size) : { rows: sortedRows, page: 1, pages: 1 });
	/** Pages shown below 640 px with `phoneMore`. */
	let more = $state(1);
	/** The whole list is open. A later page from the start (one kept in the address) opens it too. */
	let all = $state(untrack(() => page > 1));
	const few = $derived(limit !== undefined && limit >= 1 && !all ? firstRows(sortedRows, limit, keep) : sortedRows);
	const hidden = $derived(sortedRows.length - few.length);
	const growing = $derived(phoneMore && size !== undefined && phone.current);
	const shown = $derived(hidden > 0 ? few : growing && size ? sortedRows.slice(0, more * size) : paged.rows);
	const pageKeys = $derived(shown.map(rowKey));
	const headerState = $derived(pageState(selected, pageKeys));
	const smallest = $derived(Math.min(...(pageSizes?.length ? pageSizes : [size ?? Infinity])));
	const showPager = $derived(size !== undefined && sortedRows.length > smallest && !growing && hidden === 0);
	const showMore = $derived(growing && size !== undefined && sortedRows.length > size && hidden === 0);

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
		if (seen !== undefined && next !== seen) {
			if (untrack(() => page) !== 1) untrack(() => (page = 1));
			untrack(() => (more = 1));
		}
		seen = next;
	});

	let body: HTMLElement | null = $state(null);

	// The button goes, so focus moves on to the first row it brought in, or to the first row when the
	// page that opens holds only rows that were in view.
	async function showAll() {
		const before = new Set(pageKeys);
		all = true;
		await tick();
		const index = Math.max(0, shown.findIndex((row) => !before.has(rowKey(row))));
		body?.querySelectorAll<HTMLElement>(":scope > [data-slot=table-row]")[index]?.focus();
	}

	function open(event: KeyboardEvent, row: Row) {
		if (event.target !== event.currentTarget || (event.key !== "Enter" && event.key !== " ")) return;
		event.preventDefault();
		onrowclick?.(row);
	}

	const kinds = $derived(stackKinds(columns));
	const sortable = $derived(columns.filter((column) => column.sortable && (column.value || column.compare)));
	const sorted = $derived(sortable.find((column) => column.key === current?.key) ?? null);
	const tips = $derived(columns.flatMap((column) => (column.tip ? [{ label: column.label, text: column.tip }] : [])));
	const sortText = $derived(sortLabel ?? kitText("sort"));
	let sortOpen = $state(false);

	function choose(column: Column<Row>) {
		sort = nextSort(column, current);
	}

	function sortName(column: Column<Row>): string {
		return kitText(current?.key === column.key ? "sorted_by" : "sort_by", { column: column.label });
	}

	function text(row: Row, column: Column<Row>): string {
		const value = column.value?.(row);
		return value == null ? "" : String(value);
	}

	/**
	 * A field with no value: hidden in the stacked layout. Only known when there is no `cell` snippet to decide.
	 * An `interactive` field stays: its cell holds a control (a picker for a blank value, say).
	 */
	function blank(row: Row, column: Column<Row>): boolean {
		return !column.interactive && column.value !== undefined && text(row, column).trim() === "";
	}

	// Stacked, the row has room for a cell's whole text: content cut with `truncate` wraps instead.
	const UNCUT =
		"max-sm:[&_.truncate]:max-w-none max-sm:[&_.truncate]:overflow-visible max-sm:[&_.truncate]:whitespace-normal max-sm:[&_.truncate]:[text-overflow:clip] max-sm:[&_.truncate]:[overflow-wrap:anywhere]";
	const CELL = `max-sm:block max-sm:min-w-0 max-sm:max-w-full max-sm:p-0 max-sm:text-left max-sm:whitespace-normal max-sm:[overflow-wrap:anywhere] ${UNCUT}`;
	/** A link in a stacked title or field: 44 px tall to tap. A Badge link keeps its pill height. */
	const LINK =
		"max-sm:[&_a:not([data-slot=badge])]:inline-flex max-sm:[&_a:not([data-slot=badge])]:min-h-11 max-sm:[&_a:not([data-slot=badge])]:items-center";
	const KIND = {
		title: `max-sm:order-first max-sm:basis-full max-sm:text-base max-sm:font-medium ${LINK}`,
		field: `max-sm:before:content-[attr(data-label)] max-sm:before:text-muted-foreground max-sm:before:mr-1 max-sm:before:text-xs ${LINK}`,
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
	{#if sortable.length > 0 || (stack && (selectable || tips.length > 0))}
		<div class="flex flex-wrap items-center gap-3 sm:hidden">
			{#if stack && selectable}
				<label class="text-muted-foreground flex min-h-11 items-center gap-2 text-sm">
					<Checkbox
						checked={headerState === "all"}
						indeterminate={headerState === "some"}
						onCheckedChange={(value) => (selected = setPage(selected, pageKeys, value === true))}
					/>
					{kitText("select_page")}
				</label>
			{/if}
			{#if sortable.length > 0}
				<BottomSheet
					bind:open={sortOpen}
					title={sortText}
					triggerClass={cn(buttonVariants({ variant: "outline" }), "mb-1 w-fit max-sm:min-h-11 sm:hidden")}
					triggerLabel={sorted ? kitText(current?.dir === "asc" ? "sorted_ascending" : "sorted_descending", { label: sortText, column: sorted.label }) : sortText}
				>
					{#snippet trigger()}
						<ArrowUpDown class="size-3.5" aria-hidden="true" />{sorted ? kitText("label_value", { label: sortText, value: sorted.label }) : sortText}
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
			{#if stack}<ColumnTips {tips} />{/if}
		</div>
	{/if}
	<Table.Root aria-label={label} role="table" class={cn(stack && "max-sm:block")}>
		<Table.Header role="rowgroup" class={cn(stack && "max-sm:hidden")}>
			<Table.Row role="row">
				{#if detail}
					<Table.Head scope="col" class="w-10"><span class="sr-only">{kitText("details")}</span></Table.Head>
				{/if}
				{#if selectable}
					<Table.Head scope="col" class="w-10">
						<Checkbox
							aria-label={kitText("select_all_rows")}
							checked={headerState === "all"}
							indeterminate={headerState === "some"}
							onCheckedChange={(value) => (selected = setPage(selected, pageKeys, value === true))}
						/>
					</Table.Head>
				{/if}
				{#each columns as column (column.key)}
					<Table.Head
						scope="col"
						class={cn(column.numeric && "text-right", column.class, column.hideBelowSm && "max-sm:hidden")}
						aria-sort={ariaSort(column, current)}
						aria-label={column.tip ? column.label : undefined}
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
						{#if column.tip}<HelpTip label={kitText("about_column", { column: column.label })} text={column.tip} />{/if}
					</Table.Head>
				{/each}
			</Table.Row>
		</Table.Header>
		<Table.Body bind:ref={body} role="rowgroup" class={cn(stack && "max-sm:block")}>
			{#each shown as row, index (rowKey(row))}
				{@const key = rowKey(row)}
				{@const opens = canExpand(row)}
				{@const isOpen = opens && expanded.has(key)}
				{@const detailId = `${uid}-detail-${index}`}
				<Table.Row
					role="row"
					data-state={selectable && selected.has(key) ? "selected" : undefined}
					data-active={activeKey === key ? "" : undefined}
					aria-current={activeKey === key ? "true" : undefined}
					tabindex={onrowclick ? 0 : limit === undefined ? undefined : -1}
					aria-label={onrowclick ? (rowOpenLabel?.(row) ?? rowLabel?.(row) ?? key) : undefined}
					data-expanded={opens ? String(isOpen) : undefined}
					onclick={onrowclick ? () => onrowclick(row) : opens ? (event: MouseEvent) => rowClick(event, row) : undefined}
					onkeydown={onrowclick ? (event: KeyboardEvent) => open(event, row) : undefined}
					class={cn(
						onrowclick && "focus-visible:outline-ring cursor-pointer focus-visible:outline-2 focus-visible:-outline-offset-2",
						!onrowclick && opens && "cursor-pointer",
						!onrowclick && limit !== undefined && "outline-none",
						isOpen && "border-b-0",
						activeKey === key && "bg-accent hover:bg-accent",
						stack && "max-sm:flex max-sm:flex-wrap max-sm:items-center max-sm:gap-x-4 max-sm:gap-y-1 max-sm:py-3",
						stack && leading > 0 && "max-sm:relative",
						stack && leading === 1 && "max-sm:pl-12",
						stack && leading === 2 && "max-sm:pl-23"
					)}
				>
					{#if detail}
						<Table.Cell
							role="cell"
							class={cn("w-10", stack && "max-sm:absolute max-sm:top-1 max-sm:left-0 max-sm:p-0")}
							data-slot="data-table-toggle"
						>
							{#if opens}
								<Button
									type="button"
									variant="ghost"
									size="icon-sm"
									aria-expanded={isOpen}
									aria-controls={detailId}
									aria-label={expandLabel?.(row) ?? kitText("details_of", { row: rowLabel?.(row) ?? key })}
									onclick={(event: MouseEvent) => {
										event.stopPropagation();
										toggle(row);
									}}
								>
									<ChevronRight class={cn("size-4 motion-safe:transition-transform", isOpen && "rotate-90")} aria-hidden="true" />
								</Button>
							{:else}
								<span class="block size-7 shrink-0 max-sm:size-11" aria-hidden="true"></span>
							{/if}
						</Table.Cell>
					{/if}
					{#if selectable}
						<Table.Cell
							role="cell"
							class={cn("w-10", stack && "max-sm:absolute max-sm:top-1 max-sm:p-0", stack && (detail ? "max-sm:left-11" : "max-sm:left-0"))}
							onclick={(event: MouseEvent) => event.stopPropagation()}
						>
							<!-- 44 px to tap on a phone; the label passes its clicks to the checkbox. -->
							<label class={cn("flex items-center", stack && "max-sm:size-11 max-sm:justify-center")}>
								<Checkbox
									aria-label={kitText("select_row", { row: rowLabel?.(row) ?? key })}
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
							data-opens-row={onrowclick && !column.interactive ? "" : undefined}
							onclick={column.interactive ? (event: MouseEvent) => event.stopPropagation() : undefined}
							class={cn(
								column.numeric && "text-right tabular-nums",
								column.class,
								column.interactive && (onrowclick || opens) && "cursor-default",
								column.hideBelowSm && "max-sm:hidden",
								stack && CELL,
								stack && KIND[kind],
								stack && kind === "field" && blank(row, column) && "max-sm:hidden"
							)}
						>
							{#if cell}{@render cell(row, column)}{:else}{text(row, column)}{/if}
						</Table.Cell>
					{/each}
				</Table.Row>
				{#if opens && detail}
					<!-- Kept in the page while closed, so the arrow's aria-controls always names it. When columns
					     hide below 640 px, one cell spans the wide layout's columns and another the phone's, so
					     neither adds empty columns; the detail renders in the one on view. -->
					<Table.Row
						id={detailId}
						role="row"
						hidden={!isOpen}
						data-slot="data-table-detail"
						class={cn("hover:bg-transparent", stack && isOpen && "max-sm:block max-sm:pb-3")}
					>
						<Table.Cell role="cell" colspan={leading} class={cn("p-0", stack && "max-sm:hidden")}></Table.Cell>
						<Table.Cell
							role="cell"
							colspan={spans.wide}
							class={cn("px-2 pt-0 pb-3 align-top whitespace-normal", spans.narrow !== null && "max-sm:hidden", stack && "max-sm:block max-sm:p-0")}
						>
							{#if isOpen && (spans.narrow === null || !phone.current)}{@render detail(row)}{/if}
						</Table.Cell>
						{#if spans.narrow !== null}
							<Table.Cell
								role="cell"
								colspan={spans.narrow}
								class={cn("px-2 pt-0 pb-3 align-top whitespace-normal sm:hidden", stack && "max-sm:block max-sm:p-0")}
							>
								{#if isOpen && phone.current}{@render detail(row)}{/if}
							</Table.Cell>
						{/if}
					</Table.Row>
				{/if}
			{/each}
		</Table.Body>
	</Table.Root>
	{#if hidden > 0}
		<!-- With a pager the button opens a page, not every row, so it names no number. -->
		<Button type="button" variant="ghost" class="border-t-border min-h-11 w-full rounded-none focus-visible:ring-inset" onclick={showAll}>
			{size !== undefined && sortedRows.length > size ? kitText("show_all") : kitText("show_more", { count: hidden })}
		</Button>
	{/if}
	{#if showMore && size !== undefined}
		<LoadMore count={sortedRows.length} shown={shown.length} onmore={() => (more += 1)} label={moreLabel} text={moreText} />
	{/if}
	{#if showPager || (selectable && selected.size > 0)}
		<div class="text-muted-foreground flex flex-wrap items-center justify-end gap-x-3 gap-y-1 py-2 text-sm" data-slot="data-table-pager">
			{#if selectable && selected.size > 0}
				<span class="mr-auto" aria-live="polite">{kitText("selected_count", { count: selected.size })}</span>
			{/if}
			{#if showPager && size !== undefined}
				<Pager
					class="py-0"
					count={sortedRows.length}
					{pageSizes}
					bind:page={() => paged.page, (next) => (page = next)}
					bind:pageSize={() => size, (next) => (pageSize = next)}
				/>
			{/if}
		</div>
	{/if}
{/if}
