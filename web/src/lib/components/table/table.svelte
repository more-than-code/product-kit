<script lang="ts">
	import { cn, type WithElementRef } from "../../utils.js";
	import type { HTMLTableAttributes } from "svelte/elements";
	import { labelCells } from "./label-cells.js";

	let {
		ref = $bindable(null),
		class: className,
		children,
		stackLabels = false,
		...restProps
	}: WithElementRef<HTMLTableAttributes> & {
		/** Copy column headings onto body cells as data-label, for a stacked phone layout. */
		stackLabels?: boolean;
	} = $props();
</script>

<div data-slot="table-container" class="relative w-full overflow-x-auto">
	<table bind:this={ref} {@attach stackLabels && labelCells} data-slot="table" class={cn("w-full caption-bottom text-sm", className)} {...restProps}>
		{@render children?.()}
	</table>
</div>
