<script lang="ts" module>
	/** One line of activity, in the product's words. */
	export type ActivityEntry = {
		/** What happened, such as "Claude · Read a report". */
		text: string;
		/** How it ended, in muted text after it. */
		outcome?: string;
		/** When, already written out in the person's own format. */
		time: string;
	};
</script>

<script lang="ts">
	import { tick } from "svelte";
	import { Button } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * What happened lately, short: the newest few entries, then "Show all", which opens the rest in place.
	 * It goes last on its page, in a `SettingsGroup` that names it, so a long history never pushes
	 * anything out of sight; the guard reports an action under it (README, "Page layout"). The product
	 * passes every entry it has loaded, newest first. Every word is shown as text.
	 */
	let {
		entries,
		limit = 5,
		emptyText,
		showAllLabel,
		class: className,
	}: {
		/** Newest first. */
		entries: readonly ActivityEntry[];
		/** How many show before "Show all". */
		limit?: number;
		/** The line shown when nothing has happened yet. */
		emptyText: string;
		showAllLabel?: string;
		class?: string;
	} = $props();

	let list: HTMLUListElement | undefined = $state();
	let all = $state(false);
	const shown = $derived(all ? entries : entries.slice(0, limit));

	// The button goes, so focus moves on to the first entry it brought in.
	async function showAll() {
		all = true;
		await tick();
		(list?.children[limit] as HTMLElement | undefined)?.focus();
	}
</script>

{#if entries.length === 0}
	<p data-slot="activity-empty" class={cn("px-4 py-3 text-sm text-muted-foreground", className)}>{emptyText}</p>
{:else}
	<div data-slot="activity-list" class={cn("min-w-0 divide-y divide-border", className)}>
		<ul bind:this={list} class="divide-y divide-border">
			{#each shown as entry}
				<li tabindex="-1" class="px-4 py-2.5 outline-none">
					<p class="text-sm wrap-anywhere">
						{entry.text}{#if entry.outcome}<span class="text-muted-foreground">{` · ${entry.outcome}`}</span>{/if}
					</p>
					<p class="text-xs text-muted-foreground">{entry.time}</p>
				</li>
			{/each}
		</ul>
		{#if shown.length < entries.length}
			<Button variant="ghost" class="min-h-11 w-full rounded-none focus-visible:ring-inset" onclick={showAll}>{showAllLabel ?? kitText("show_all")}</Button>
		{/if}
	</div>
{/if}
