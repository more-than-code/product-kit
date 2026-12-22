<script lang="ts">
	import type { WithElementRef } from "../../utils.js";
	import { cn } from "../../utils.js";
	import type { HTMLAttributes } from "svelte/elements";
	import { kitText } from "../i18n/kit-text.svelte.js";

	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLElement>> = $props();
</script>

<nav
	bind:this={ref}
	data-slot="breadcrumb"
	aria-label={kitText("breadcrumb_nav")}
	class={cn(className)}
	{...restProps}
>
	{@render children?.()}
</nav>
