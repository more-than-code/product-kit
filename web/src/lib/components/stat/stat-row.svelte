<script lang="ts">
	// A few labelled totals above a table or on a page: 2 columns below 640 px, `columns` from
	// there up (lifted from SKF Cloud's UsageTotals, DD 1zpj). It draws no card: wrap it in one
	// (Card.Root size="sm" + Card.Content) where the page wants a box.
	import { cn, type WithElementRef } from "../../utils.js";
	import type { HTMLAttributes } from "svelte/elements";

	const wide = {
		2: "sm:grid-cols-2",
		3: "sm:grid-cols-3",
		4: "sm:grid-cols-4",
	} as const;

	let {
		ref = $bindable(null),
		columns = 4,
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDListElement>> & { columns?: 2 | 3 | 4 } = $props();
</script>

<dl
	bind:this={ref}
	data-slot="stat-row"
	class={cn("grid grid-cols-2 gap-x-6 gap-y-3", wide[columns] ?? wide[4], className)}
	{...restProps}
>
	{@render children?.()}
</dl>
