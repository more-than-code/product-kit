<script lang="ts">
	import { cn, type WithElementRef } from "../../utils.js";
	import type { HTMLAttributes } from "svelte/elements";

	/**
	 * One share of a whole, such as how much of a disk is in use: a thin bar and what it says in
	 * words. The words carry the meaning, so the bar is hidden from screen readers, and a change is
	 * not announced. To compare several values, use `BarList`.
	 */
	let {
		ref = $bindable(null),
		value,
		max = 100,
		text,
		class: className,
		...restProps
	}: WithElementRef<Omit<HTMLAttributes<HTMLDivElement>, "children">> & {
		/** How much, on the scale of `max`. `null` while it is not known: the bar is then a dashed outline, so it does not read as zero. */
		value: number | null | undefined;
		/** The value that fills the whole bar. */
		max?: number;
		/** The value in words ("19% in use"), or why there is none ("No recent reading"). */
		text: string;
	} = $props();

	const known = $derived(value != null && Number.isFinite(value));
	const width = $derived(known && max > 0 ? Math.min(100, Math.max(0, (value! / max) * 100)) : 0);
</script>

<div bind:this={ref} data-slot="meter" class={cn("flex min-w-0 flex-col gap-1", className)} {...restProps}>
	<div
		data-slot="meter-track"
		aria-hidden="true"
		class={cn("h-1.5 overflow-hidden rounded-full", known ? "bg-foreground/10" : "border border-dashed border-muted-foreground/60")}
	>
		{#if width > 0}
			<div data-slot="meter-bar" class="h-full min-w-1 rounded-full bg-primary" style:width="{width}%"></div>
		{/if}
	</div>
	<span data-slot="meter-text" class="text-xs wrap-anywhere text-muted-foreground tabular-nums">{text}</span>
</div>
