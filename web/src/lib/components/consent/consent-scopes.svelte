<script lang="ts" module>
	export type ConsentScope = {
		value: string;
		label: string;
		/** Always granted: shown with a check mark, never a box, and never in `value`. */
		locked?: boolean;
	};
</script>

<script lang="ts">
	import type { Snippet } from "svelte";
	import Check from "@lucide/svelte/icons/check";
	import { Checkbox } from "../checkbox/index.js";
	import { Label } from "../label/index.js";
	import { cn } from "../../utils.js";

	/**
	 * The "It will be able to" list of a consent card: locked items always granted, the rest a tick
	 * box each. `value` holds the ticked optional values in `items` order. With `name`, each box is a
	 * form field of that name (Briefed posts `scope`).
	 */
	let {
		legend,
		items,
		value = $bindable([]),
		name,
		children,
		class: className,
	}: {
		legend: string;
		items: ConsentScope[];
		value?: string[];
		name?: string;
		children?: Snippet;
		class?: string;
	} = $props();

	const uid = $props.id();

	function set(item: string, on: boolean) {
		value = items.filter((i) => !i.locked && (i.value === item ? on : value.includes(i.value))).map((i) => i.value);
	}
</script>

<fieldset data-slot="consent-scopes" class={cn("flex flex-col gap-2", className)}>
	<legend class="mb-2 text-sm font-medium">{legend}</legend>
	{#each items as item, i (item.value)}
		{#if item.locked}
			<p data-scope={item.value} class="flex items-center gap-2 text-sm">
				<Check class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />{item.label}
			</p>
		{:else}
			<Label data-scope={item.value} class="items-start font-normal leading-snug max-sm:min-h-11" for="{uid}-{i}">
				<Checkbox id="{uid}-{i}" class="mt-0.5" {name} value={item.value} checked={value.includes(item.value)} onCheckedChange={(on) => set(item.value, on === true)} />
				<span class="break-words">{item.label}</span>
			</Label>
		{/if}
	{/each}
	{#if children}<div class="text-xs text-muted-foreground">{@render children()}</div>{/if}
</fieldset>
