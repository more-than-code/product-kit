<script lang="ts">
	// shadcn-svelte's native-select (nova style, the kit input's look): a real <select>, so the
	// phone's own picker, the keyboard and form validation come from the browser. Below 640 px it
	// is 44 px tall with 16 px text, like the kit's other phone targets, so iOS does not zoom in.
	// Both, and the arrow's room, hold when `selectClass` is the class of the input beside it.
	import { cn, type WithElementRef } from "../../utils.js";
	import type { HTMLSelectAttributes } from "svelte/elements";
	import ChevronDownIcon from "@lucide/svelte/icons/chevron-down";

	type NativeSelectProps = Omit<WithElementRef<HTMLSelectAttributes, HTMLSelectElement>, "size"> & {
		size?: "sm" | "default";
		/** Classes for the select itself, such as the height and background of the input beside it. Width and margin go in `class`, on the wrapper. */
		selectClass?: string;
	};

	let {
		ref = $bindable(null),
		value = $bindable(),
		class: className,
		selectClass,
		size = "default",
		children,
		...restProps
	}: NativeSelectProps = $props();
</script>

<div
	class={cn("group/native-select relative w-fit has-[select:disabled]:opacity-50", className)}
	data-slot="native-select-wrapper"
	data-size={size}
>
	<select
		bind:value
		bind:this={ref}
		data-slot="native-select"
		data-size={size}
		class={cn(
			"border-input placeholder:text-muted-foreground selection:bg-primary selection:text-primary-foreground dark:bg-input/30 dark:hover:bg-input/50 focus-visible:border-ring focus-visible:ring-ring/50 aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive dark:aria-invalid:border-destructive/50 h-8 w-full min-w-0 appearance-none rounded-lg border bg-transparent py-1 pl-2.5 text-base transition-colors outline-none select-none focus-visible:ring-3 aria-invalid:ring-3 disabled:pointer-events-none disabled:cursor-not-allowed data-[size=sm]:h-7 data-[size=sm]:rounded-[min(var(--radius-md),10px)] data-[size=sm]:py-0.5 max-sm:h-11 max-sm:data-[size=sm]:h-11 max-sm:text-base md:text-sm",
			selectClass,
			"pr-8"
		)}
		{...restProps}
	>
		{@render children?.()}
	</select>
	<ChevronDownIcon
		class="text-muted-foreground pointer-events-none absolute top-1/2 right-2.5 size-4 -translate-y-1/2 select-none"
		aria-hidden="true"
		data-slot="native-select-icon"
	/>
</div>
