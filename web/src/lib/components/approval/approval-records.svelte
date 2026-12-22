<script lang="ts" module>
	export type ApprovalRecord = { title: string; href?: string };
</script>

<script lang="ts">
	import { cn } from "../../utils.js";
	import { recordHref } from "./href.js";

	/**
	 * The records a delete removes. A title is a link only when its `href` is a path on this site or an
	 * absolute `https:` address; with any other `href` it is plain text.
	 */
	let {
		label,
		records,
		emptyText,
		class: className,
	}: {
		label: string;
		records: ApprovalRecord[];
		/** Shown in place of the list when no record is left to delete. */
		emptyText: string;
		class?: string;
	} = $props();

	const uid = $props.id();
</script>

<div data-slot="approval-records" class={cn("text-sm", className)}>
	{#if records.length}
		<p id="{uid}-label" class="text-xs text-muted-foreground">{label}</p>
		<ul aria-labelledby="{uid}-label" class="mt-1 divide-y divide-border border-y border-border">
			{#each records as record}
				{@const href = recordHref(record.href)}
				<li class="flex min-w-0 items-center max-sm:min-h-11">
					{#if href}
						<a {href} class="flex min-w-0 flex-1 items-center py-2 underline underline-offset-3 max-sm:min-h-11"><span class="min-w-0 wrap-anywhere">{record.title}</span></a>
					{:else}
						<span class="min-w-0 py-2 wrap-anywhere">{record.title}</span>
					{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<p class="text-muted-foreground">{emptyText}</p>
	{/if}
</div>
