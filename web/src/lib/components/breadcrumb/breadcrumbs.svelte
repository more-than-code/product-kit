<script lang="ts" module>
	export type BreadcrumbsItem = { label: string; href?: string };
</script>

<script lang="ts">
	import ChevronLeft from "@lucide/svelte/icons/chevron-left";
	import Root from "./breadcrumb.svelte";
	import List from "./breadcrumb-list.svelte";
	import Item from "./breadcrumb-item.svelte";
	import Link from "./breadcrumb-link.svelte";
	import Page from "./breadcrumb-page.svelte";
	import Separator from "./breadcrumb-separator.svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * A page's fixed place in the product, for `PageHeader`'s `before` slot (README, "Breadcrumbs").
	 * An item with `href` is a link. The last item without one is the current page
	 * (`aria-current="page"`); an earlier one without `href` is plain text ("Account menu", say).
	 * Below 640 px one item shows: the nearest link above the page, as a way back with room for a thumb.
	 */
	let {
		items,
		label,
		class: className,
	}: {
		items: readonly BreadcrumbsItem[];
		/** The nav's accessible name. */
		label?: string;
		class?: string;
	} = $props();

	/** The one item a phone shows: the last link, or else what stands above the page. */
	const link = $derived(items.map((item) => Boolean(item.href)).lastIndexOf(true));
	const onPhone = $derived(link >= 0 ? link : Math.max(0, items.length - 2));
</script>

<Root aria-label={label ?? kitText("breadcrumb")} class={className}>
	<List>
		{#each items as item, index (index)}
			{#if index > 0}
				<Separator class="max-sm:hidden" />
			{/if}
			<Item class={index === onPhone ? "min-w-0 wrap-anywhere" : "min-w-0 wrap-anywhere max-sm:hidden"}>
				{#if item.href}
					<Link
						href={item.href}
						class="max-sm:text-primary flex min-w-0 items-center gap-1 underline-offset-4 hover:underline max-sm:-ml-1 max-sm:min-h-11 max-sm:text-base max-sm:font-medium"
					>
						<ChevronLeft aria-hidden="true" class="size-5 shrink-0 sm:hidden" />
						<span class="min-w-0 max-sm:line-clamp-1">{item.label}</span>
					</Link>
				{:else if index === items.length - 1}
					<Page>{item.label}</Page>
				{:else}
					<span data-slot="breadcrumb-text" class="min-w-0">{item.label}</span>
				{/if}
			</Item>
		{/each}
	</List>
</Root>
