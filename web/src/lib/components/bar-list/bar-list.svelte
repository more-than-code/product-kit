<script lang="ts" module>
	import type { BadgeTone } from "../badge/index.js";

	/** One row, in the product's words. */
	export type BarListItem = {
		name: string;
		/** The number as people read it, short since it stays on one line ("9", "4 · 40%"), or why there is none yet ("Not enough writing yet"). */
		value: string | number;
		/** How long the bar is, on the list's scale. Leave it out while there is too little to show: no bar is filled. */
		amount?: number | null;
		/** A muted line under the bar, such as a trend. */
		note?: string;
		/** A few words on the right under the bar, such as "Most slips". */
		tag?: string;
		/** Marks the row: colours its bar and tag. Give it a `tag` too, so colour is not the only sign. */
		tone?: Exclude<BadgeTone, "neutral">;
	};
</script>

<script lang="ts">
	import { cn, type WithElementRef } from "../../utils.js";
	import type { HTMLAttributes } from "svelte/elements";

	/**
	 * A few values to compare, one thin bar each on one scale, in the order given. The value is
	 * text, so the bars are hidden from screen readers. It draws no card and no title: name it
	 * with `aria-label` or `aria-labelledby`.
	 */
	let {
		ref = $bindable(null),
		items,
		max,
		class: className,
		...restProps
	}: WithElementRef<Omit<HTMLAttributes<HTMLUListElement>, "children">> & {
		items: readonly BarListItem[];
		/** The amount that fills a whole bar. */
		max: number;
	} = $props();

	const toneClass = {
		info: { bar: "bg-info", tag: "text-info" },
		success: { bar: "bg-success", tag: "text-success" },
		warning: { bar: "bg-warning", tag: "text-warning" },
		error: { bar: "bg-destructive", tag: "text-destructive" },
	} as const;

	/** 0 to 100. */
	function percent(amount: number): number {
		return max > 0 && amount > 0 ? Math.min(100, (amount / max) * 100) : 0;
	}
</script>

<ul bind:this={ref} data-slot="bar-list" class={cn("flex min-w-0 flex-col gap-3.5", className)} {...restProps}>
	{#each items as item}
		{@const empty = item.amount == null}
		{@const width = percent(item.amount ?? 0)}
		{@const tone = item.tone && toneClass[item.tone]}
		<li data-slot="bar-list-item" data-tone={item.tone} class="flex flex-col gap-1.5 text-sm">
			<div class="flex items-baseline justify-between gap-3">
				<span data-slot="bar-list-name" class="min-w-0 font-medium wrap-anywhere">{item.name}</span>
				<span
					data-slot="bar-list-value"
					class={cn("text-right tabular-nums", empty ? "wrap-break-word text-muted-foreground" : "shrink-0 font-medium whitespace-nowrap")}
				>{item.value}</span>
			</div>
			<!-- Dashed while there is no amount, so it does not read as zero. -->
			<div
				data-slot="bar-list-track"
				aria-hidden="true"
				class={cn("h-2 overflow-hidden rounded-full", empty ? "border border-dashed border-muted-foreground/60" : "bg-foreground/10")}
			>
				{#if width > 0}
					<div data-slot="bar-list-bar" class={cn("h-full min-w-2 rounded-full", tone?.bar ?? "bg-primary")} style:width="{width}%"></div>
				{/if}
			</div>
			{#if item.note || item.tag}
				<div class="flex items-baseline justify-between gap-3 text-xs text-muted-foreground">
					{#if item.note}<span data-slot="bar-list-note" class="min-w-0 wrap-anywhere">{item.note}</span>{/if}
					{#if item.tag}<span data-slot="bar-list-tag" class={cn("ms-auto text-right wrap-break-word", tone?.tag)}>{item.tag}</span>{/if}
				</div>
			{/if}
		</li>
	{/each}
</ul>
