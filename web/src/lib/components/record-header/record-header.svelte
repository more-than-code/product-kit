<script lang="ts">
	import type { Snippet } from "svelte";
	import { cn } from "../../utils.js";

	/**
	 * The heading block of one record or document (a report, a defect, a host). Five rows in a fixed
	 * order, each left out when nothing is passed for it: the title (full width, nothing beside
	 * it), a context line (`recordId` and the product's own `context` words), the `labels` (a list
	 * of `RecordLabel`s named by `labelsLabel`), one muted `details` line, and a toolbar with
	 * `controls` on the left and `actions` on the right. Layout follows the header's own width
	 * (container queries), so it fits a side pane or dialog; only the 44 px touch height follows
	 * the screen (below 768 px). The kit holds no words: every text is the product's.
	 */
	let {
		title,
		headingId,
		level = 1,
		recordId,
		labelsLabel,
		before,
		context,
		labels,
		details,
		controls,
		actions,
		class: className,
	}: {
		title: string;
		headingId?: string;
		/** 2 inside a dialog or pane that already has an h1. */
		level?: 1 | 2;
		recordId?: string;
		/** The labels list's accessible name, in the product's words. */
		labelsLabel?: string;
		/** Breadcrumbs, as on `PageHeader`. */
		before?: Snippet;
		context?: Snippet;
		/** One or more `RecordLabel`s. */
		labels?: Snippet;
		details?: Snippet;
		controls?: Snippet;
		actions?: Snippet;
		class?: string;
	} = $props();

	// Below 768 px of screen every kit control in the toolbar is at least 44 px tall.
	const TOUCH =
		"max-md:[&_:is([data-slot=button],[data-slot=select-trigger],[data-slot=native-select],[data-slot=toggle],[data-slot=toggle-group-item],[data-slot=input],[data-slot=input-group])]:min-h-11";
</script>

<header data-slot="record-header" class={cn("@container/record-header flex min-w-0 flex-col gap-2", className)}>
	{@render before?.()}
	<svelte:element
		this={level === 2 ? "h2" : "h1"}
		id={headingId}
		data-slot="record-header-title"
		class="text-xl leading-tight font-semibold tracking-tight text-balance wrap-anywhere @lg/record-header:text-2xl"
	>
		{title}
	</svelte:element>
	{#if recordId || context}
		<div data-slot="record-header-context" class="text-muted-foreground min-w-0 text-sm wrap-anywhere">
			{#if recordId}<span class="text-foreground font-medium">{recordId}</span>{/if}
			{#if recordId && context}<span aria-hidden="true"> · </span>{/if}
			{@render context?.()}
		</div>
	{/if}
	{#if labels}
		<ul data-slot="record-header-labels" aria-label={labelsLabel} class="m-0 flex min-w-0 list-none flex-wrap items-center gap-1.5 p-0">
			{@render labels()}
		</ul>
	{/if}
	{#if details}
		<div data-slot="record-header-details" class="text-muted-foreground min-w-0 text-xs wrap-anywhere">{@render details()}</div>
	{/if}
	{#if controls || actions}
		<div
			data-slot="record-header-toolbar"
			class={cn("border-border mt-1 flex min-w-0 flex-wrap items-center justify-between gap-x-4 gap-y-2 border-y py-2", TOUCH)}
		>
			{#if controls}
				<div data-slot="record-header-controls" class="flex min-w-0 flex-wrap items-center gap-2 @max-sm/record-header:w-full">
					{@render controls()}
				</div>
			{/if}
			{#if actions}
				<div data-slot="record-header-actions" class="flex min-w-0 flex-wrap items-center gap-2 @max-sm/record-header:w-full">
					{@render actions()}
				</div>
			{/if}
		</div>
	{/if}
</header>
