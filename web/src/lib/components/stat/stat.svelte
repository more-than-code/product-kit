<script lang="ts">
	// One labelled total in a StatRow: a small muted label, the value in tabular numbers and an
	// optional muted line under it. `value` is text; pass `children` for a value with markup.
	import { cn, type WithElementRef } from "../../utils.js";
	import type { Snippet } from "svelte";
	import type { HTMLAttributes } from "svelte/elements";

	let {
		ref = $bindable(null),
		label,
		value,
		hint,
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> & {
		label: string;
		value?: string | number;
		hint?: string | Snippet;
		children?: Snippet;
	} = $props();
</script>

<div bind:this={ref} data-slot="stat" class={cn("min-w-0", className)} {...restProps}>
	<dt data-slot="stat-label" class="text-xs text-muted-foreground">{label}</dt>
	<dd data-slot="stat-value" class="text-lg font-medium break-words tabular-nums">
		{#if children}{@render children()}{:else}{value}{/if}
	</dd>
	{#if hint}
		<dd data-slot="stat-hint" class="text-xs text-muted-foreground">
			{#if typeof hint === "string"}{hint}{:else}{@render hint()}{/if}
		</dd>
	{/if}
</div>
