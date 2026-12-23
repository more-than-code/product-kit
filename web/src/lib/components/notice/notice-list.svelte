<script lang="ts" module>
	/** One thing the person should act on. */
	export type NoticeItem = {
		/** What is wrong. */
		text: string;
		/** What to do about it, in muted text under it. */
		advice?: string;
	};

	/** What the person may want to know but need not act on. */
	export type NoticeInfo = {
		/** All of it in one line, with its count: "14 skills install on workstations only". */
		summary: string;
		/** The lines "Show details" opens. With none, nothing of `info` shows. */
		lines: readonly string[];
	};
</script>

<script lang="ts">
	import { tick } from "svelte";
	import Info from "@lucide/svelte/icons/info";
	import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
	import * as Alert from "../alert/index.js";
	import { Button } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * A page's standing notice when it has many lines, kept short. `items` need action: they stay in
	 * view, the first `limit` of them, then "Show 4 more". `info` is one line with "Show details",
	 * closed at first. With items it is a warning, with only `info` it is quiet, with neither it is
	 * nothing. The product decides which is which and writes the text, which shows as text.
	 *
	 * It is not a live message, since opening it would read every line aloud: say what just happened
	 * with `Notice`.
	 */
	let {
		items = [],
		info,
		limit = 3,
		showDetailsLabel,
		hideDetailsLabel,
		showMoreLabel,
		class: className,
	}: {
		items?: readonly NoticeItem[];
		info?: NoticeInfo;
		/** How many items show before "Show more". */
		limit?: number;
		showDetailsLabel?: string;
		hideDetailsLabel?: string;
		/** The words of the button that shows the rest, with how many that is. */
		showMoreLabel?: (count: number) => string;
		class?: string;
	} = $props();

	const linesId = $props.id();
	let list: HTMLUListElement | undefined = $state();
	let all = $state(false);
	let open = $state(false);
	const shown = $derived(all ? items : items.slice(0, limit));
	const more = $derived(items.length - shown.length);
	const hasInfo = $derived(!!info?.lines.length);
	const warns = $derived(items.length > 0);

	// Beside text, so underlined. Its 44 px on a phone reaches into the space around the line.
	const buttonClass = "-my-1 shrink-0 px-1 underline underline-offset-4 max-sm:-my-3";

	// The button goes, so focus moves on to the first item it brought in.
	async function showAll() {
		const first = shown.length;
		all = true;
		await tick();
		(list?.children[first] as HTMLElement | undefined)?.focus();
	}
</script>

{#if warns || hasInfo}
	<Alert.Root data-slot="notice-list" data-tone={warns ? "warning" : "quiet"} role="note" class={cn(warns ? "border-warning/40 text-warning" : "text-muted-foreground", className)}>
		{#if warns}<TriangleAlert />{:else}<Info />{/if}
		<Alert.Description class="flex min-w-0 flex-col gap-2 wrap-anywhere">
			{#if warns}
				<span class="sr-only">{kitText("needs_action_prefix")}</span>
				<ul bind:this={list} data-slot="notice-items" class="flex flex-col gap-2">
					{#each shown as item}
						<li tabindex="-1" class="outline-none">
							<div class="text-foreground">{item.text}</div>
							{#if item.advice}<div>{item.advice}</div>{/if}
						</li>
					{/each}
				</ul>
				{#if more > 0}
					<Button variant="ghost" size="sm" class={cn(buttonClass, "text-foreground -ml-1 self-start")} onclick={showAll}>{showMoreLabel?.(more) ?? kitText("show_more", { count: more })}</Button>
				{/if}
			{/if}
			{#if info && hasInfo}
				<div data-slot="notice-info" class={cn(warns && "border-t pt-2")}>
					<div class="flex items-start justify-between gap-2">
						<div class="min-w-0 flex-1">{info.summary}</div>
						<Button variant="ghost" size="sm" class={cn(buttonClass, "text-foreground")} aria-expanded={open} aria-controls={linesId} onclick={() => (open = !open)}>
							{open ? (hideDetailsLabel ?? kitText("hide_details")) : (showDetailsLabel ?? kitText("show_details"))}
						</Button>
					</div>
					<ul id={linesId} hidden={!open} class="mt-2 list-disc space-y-1 pl-4">
						{#each info.lines as line}<li>{line}</li>{/each}
					</ul>
				</div>
			{/if}
		</Alert.Description>
	</Alert.Root>
{/if}
