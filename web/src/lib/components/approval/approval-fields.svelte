<script lang="ts" module>
	export type ApprovalField = {
		key: string;
		label: string;
		/** What the record holds now, for the product's `value` snippet to compare with. */
		before?: string | null;
		after: string;
	};
</script>

<script lang="ts">
	import type { Snippet } from "svelte";
	import { cn } from "../../utils.js";

	/**
	 * The fields a change sets. Without `value` only the new text is shown, with its line breaks; a
	 * product that has `before` passes `value` to draw what changes (Briefed's word diff).
	 */
	let {
		fields,
		value,
		class: className,
	}: {
		fields: ApprovalField[];
		value?: Snippet<[ApprovalField]>;
		class?: string;
	} = $props();
</script>

<dl data-slot="approval-fields" class={cn("flex flex-col gap-3 text-sm", className)}>
	{#each fields as field (field.key)}
		<div data-field={field.key} class="min-w-0">
			<dt class="text-xs text-muted-foreground wrap-anywhere">{field.label}</dt>
			<!-- One line: the value keeps its white space, so the markup must add none. -->
			<dd class="mt-1 whitespace-pre-wrap wrap-anywhere">{#if value}{@render value(field)}{:else}{field.after}{/if}</dd>
		</div>
	{/each}
</dl>
