<script lang="ts">
	import CircleHelp from "@lucide/svelte/icons/circle-help";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { buttonVariants } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import type { ColumnTip } from "./help-tip.js";

	/**
	 * Where a table's heading tips go below 640 px, when its rows stack and the headings are hidden:
	 * one button above the rows that opens every column's tip in a bottom sheet. `DataTable` shows
	 * it by itself for columns with a `tip`; put it above a `Table` whose headings hold a `HelpTip`.
	 */
	let {
		tips,
		label,
		class: className,
	}: {
		/** The columns that have a tip, in the table's order. With none, nothing shows. */
		tips: readonly ColumnTip[];
		/** The button's text and the sheet's title; default "About the columns". */
		label?: string;
		class?: string;
	} = $props();

	const title = $derived(label ?? kitText("about_columns"));
</script>

{#if tips.length > 0}
	<BottomSheet {title} triggerClass={cn(buttonVariants({ variant: "outline" }), "mb-1 w-fit sm:hidden", className)}>
		{#snippet trigger()}<CircleHelp class="size-3.5" aria-hidden="true" />{title}{/snippet}
		<dl class="flex flex-col gap-4 px-2 pb-2 text-sm" data-slot="column-tips">
			{#each tips as tip, index (index)}
				<div>
					<dt class="font-medium">{tip.label}</dt>
					<dd class="text-muted-foreground mt-1 leading-relaxed whitespace-pre-line">{tip.text}</dd>
				</div>
			{/each}
		</dl>
	</BottomSheet>
{/if}
