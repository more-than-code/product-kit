<script lang="ts">
	import Ellipsis from "@lucide/svelte/icons/ellipsis";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { SHEET_HEADING, SHEET_ROW, SHEET_RULE } from "../../phone.js";
	import { cn } from "../../utils.js";
	import { BAR_MAX, groupNav, isCurrentPath, splitNav, type NavItem } from "./app-nav.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The console's page navigation, from SKF Cloud's console. From 640 px a row of tabs (under the
	 * header, in `AppShell`); below, a bottom tab bar fixed to the screen's foot: icon over label, one
	 * equal column per tab, never scrolling, the first `barMax - 1` and a "More" bottom sheet past
	 * `barMax`, with the phone's safe-area padding. The current page has `aria-current="page"`, a
	 * full-contrast label and a tinted pill behind its icon, not colour alone. Items with a `group`
	 * form sections: a divider between sections on the tabs, a named section's heading before its
	 * tabs and in the More sheet; the bottom bar is the same with or without groups. Nothing renders
	 * without items.
	 */
	let {
		items,
		pathname,
		isCurrent = isCurrentPath,
		barMax = BAR_MAX,
		label,
		moreLabel,
	}: {
		items: readonly NavItem[];
		/** The current path (`page.url.pathname`). */
		pathname: string;
		/** Whether an item is the current page; default its path and the paths below it. */
		isCurrent?: (pathname: string, href: string) => boolean;
		/** Tabs the bottom bar holds before it shows "More". */
		barMax?: number;
		/** The navigation's accessible name. */
		label?: string;
		moreLabel?: string;
	} = $props();

	let moreOpen = $state(false);
	const name = $derived(label ?? kitText("pages"));
	const moreText = $derived(moreLabel ?? kitText("more"));
	const split = $derived(splitNav(items, barMax));
	const inMore = $derived(split.more.some((item) => isCurrent(pathname, item.href)));
	const sections = $derived(groupNav(items));
	const moreSections = $derived(groupNav(split.more));

	const TAB =
		"text-muted-foreground flex min-h-14 min-w-0 flex-col items-center justify-center gap-0.5 px-1 text-center text-xs leading-tight font-medium focus-visible:outline-ring focus-visible:outline-2 focus-visible:-outline-offset-2";
	const TAB_ON = "text-foreground font-semibold";
	const PILL = "inline-flex rounded-full px-4 py-1";
	const PILL_ON = "bg-primary/20";
	// One line, so every tab keeps the same height; `short` is for a label too long for it.
	const TAB_LABEL = "max-w-full truncate whitespace-nowrap";
</script>

{#if items.length > 0}
	<nav aria-label={name} class="flex gap-1 overflow-x-auto border-b max-sm:hidden" data-slot="app-nav-tabs">
		{#each sections as section, i (section.items[0].href)}
			{#if i > 0}<span aria-hidden="true" class="bg-border my-2 w-px shrink-0 self-stretch" data-nav-divider></span>{/if}
			<div role={section.group ? "group" : undefined} aria-label={section.group} class="flex shrink-0 gap-1">
				{#if section.group}
					<span aria-hidden="true" class="text-muted-foreground self-center px-1 text-xs font-medium whitespace-nowrap" data-nav-heading
						>{section.group}</span
					>
				{/if}
				{#each section.items as item (item.href)}
					{@const on = isCurrent(pathname, item.href)}
					<a
						href={item.href}
						aria-current={on ? "page" : undefined}
						class={cn(
							"focus-visible:outline-ring -mb-px shrink-0 border-b-2 px-3 py-2 text-sm font-medium whitespace-nowrap focus-visible:outline-2 focus-visible:-outline-offset-2",
							on ? "border-primary text-foreground" : "text-muted-foreground hover:text-foreground border-transparent"
						)}>{item.label}</a
					>
				{/each}
			</div>
		{/each}
	</nav>

	<nav
		aria-label={name}
		class="bg-background fixed inset-x-0 bottom-0 z-40 grid auto-cols-fr grid-flow-col border-t pb-[env(safe-area-inset-bottom)] sm:hidden"
		data-slot="app-nav-bar"
	>
		{#each split.bar as item (item.href)}
			{@const on = isCurrent(pathname, item.href)}
			{@const Icon = item.icon}
			<a href={item.href} aria-current={on ? "page" : undefined} class={cn(TAB, on && TAB_ON)}>
				<span class={cn(PILL, on && PILL_ON)}><Icon class="size-5" aria-hidden="true" /></span>
				<span class={TAB_LABEL} data-tab-label>{item.short ?? item.label}</span>
			</a>
		{/each}
		{#if split.more.length > 0}
			<BottomSheet
				bind:open={moreOpen}
				title={moreText}
				triggerClass={cn(TAB, inMore && TAB_ON)}
				triggerProps={{ "aria-current": inMore ? "page" : undefined }}
			>
				{#snippet trigger()}
					<span class={cn(PILL, inMore && PILL_ON)}><Ellipsis class="size-5" aria-hidden="true" /></span>
					<span class={TAB_LABEL} data-tab-label>{moreText}</span>
				{/snippet}
				{#each moreSections as section, i (section.items[0].href)}
					{#if section.group}
						<p aria-hidden="true" class={cn(SHEET_HEADING, i > 0 && "pt-3")} data-nav-heading>{section.group}</p>
					{:else if i > 0}
						<div aria-hidden="true" class={SHEET_RULE} data-nav-divider></div>
					{/if}
					<ul class="flex flex-col" aria-label={section.group}>
						{#each section.items as item (item.href)}
							{@const on = isCurrent(pathname, item.href)}
							{@const Icon = item.icon}
							<li>
								<a
									href={item.href}
									aria-current={on ? "page" : undefined}
									onclick={() => (moreOpen = false)}
									class={cn(SHEET_ROW, "font-medium", on && "text-primary font-semibold")}
								>
									<Icon class="size-5 shrink-0" aria-hidden="true" />{item.label}
								</a>
							</li>
						{/each}
					</ul>
				{/each}
			</BottomSheet>
		{/if}
	</nav>
{/if}
