<script lang="ts" module>
	export type BreadcrumbsItem = { label: string; href?: string };
</script>

<script lang="ts">
	import Root from "./breadcrumb.svelte";
	import List from "./breadcrumb-list.svelte";
	import Item from "./breadcrumb-item.svelte";
	import Link from "./breadcrumb-link.svelte";
	import Page from "./breadcrumb-page.svelte";
	import Separator from "./breadcrumb-separator.svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * A page's trail, for `PageHeader`'s `before` slot (Deploybot's `Breadcrumbs`). An item with
	 * `href` is a link. The last item without one is the current page (`aria-current="page"`); an
	 * earlier one without `href` is plain text (Skill Forge's "In no project").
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
</script>

<Root aria-label={label ?? kitText("breadcrumb")} class={className}>
	<List>
		{#each items as item, index (index)}
			{#if index > 0}
				<Separator />
			{/if}
			<Item>
				{#if item.href}
					<Link href={item.href}>{item.label}</Link>
				{:else if index === items.length - 1}
					<Page>{item.label}</Page>
				{:else}
					<span data-slot="breadcrumb-text">{item.label}</span>
				{/if}
			</Item>
		{/each}
	</List>
</Root>
