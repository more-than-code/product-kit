<script lang="ts">
	import Ellipsis from "@lucide/svelte/icons/ellipsis";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { SHEET_ROW } from "../../phone.js";
	import { cn } from "../../utils.js";
	import { BAR_MAX, isCurrentPath, splitNav, type NavItem } from "./app-nav.js";

	/**
	 * The console's page navigation, from SKF Cloud's console. From 640 px a row of tabs (under the
	 * header, in `AppShell`); below, a bottom tab bar fixed to the screen's foot: icon over label, one
	 * equal column per tab, never scrolling, the first `barMax - 1` and a "More" bottom sheet past
	 * `barMax`, with the phone's safe-area padding. The current page has `aria-current="page"`, a
	 * full-contrast label and a tinted pill behind its icon, not colour alone. Nothing renders
	 * without items.
	 */
	let {
		items,
		pathname,
		isCurrent = isCurrentPath,
		barMax = BAR_MAX,
		label = "Pages",
		moreLabel = "More",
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
	const split = $derived(splitNav(items, barMax));
	const inMore = $derived(split.more.some((item) => isCurrent(pathname, item.href)));

	const TAB =
		"text-muted-foreground flex min-h-14 min-w-0 flex-col items-center justify-center gap-0.5 px-1 text-center text-xs leading-tight font-medium focus-visible:outline-ring focus-visible:outline-2 focus-visible:-outline-offset-2";
	const TAB_ON = "text-foreground font-semibold";
	const PILL = "inline-flex rounded-full px-4 py-1";
	const PILL_ON = "bg-primary/20";
	// One line, so every tab keeps the same height; `short` is for a label too long for it.
	const TAB_LABEL = "max-w-full truncate whitespace-nowrap";
</script>

{#if items.length > 0}
	<nav aria-label={label} class="flex gap-1 overflow-x-auto border-b max-sm:hidden" data-slot="app-nav-tabs">
		{#each items as item (item.href)}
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
	</nav>

	<nav
		aria-label={label}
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
				title={moreLabel}
				triggerClass={cn(TAB, inMore && TAB_ON)}
				triggerProps={{ "aria-current": inMore ? "page" : undefined }}
			>
				{#snippet trigger()}
					<span class={cn(PILL, inMore && PILL_ON)}><Ellipsis class="size-5" aria-hidden="true" /></span>
					<span class={TAB_LABEL} data-tab-label>{moreLabel}</span>
				{/snippet}
				<ul class="flex flex-col">
					{#each split.more as item (item.href)}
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
			</BottomSheet>
		{/if}
	</nav>
{/if}
