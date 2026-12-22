<script lang="ts">
	import { untrack, type Snippet } from "svelte";
	import * as Card from "../card/index.js";
	import { cn } from "../../utils.js";

	/** The card of every account page: the page's `h1`, one line under it, the view, and the product's footer. */
	let {
		view,
		title,
		lead,
		children,
		footer,
		class: className,
	}: {
		/** Which view shows. When it changes, the heading takes focus, so a screen reader reads the new view. */
		view: string;
		title: string;
		lead?: string;
		children?: Snippet;
		footer?: Snippet;
		class?: string;
	} = $props();

	let heading: HTMLElement;
	let shown = untrack(() => view);
	$effect(() => {
		if (view === shown) return;
		shown = view;
		heading.focus();
	});
</script>

<Card.Root data-slot="account-card" data-view={view} class={cn("mx-auto w-full max-w-sm", className)}>
	<Card.Header>
		<Card.Title><h1 bind:this={heading} tabindex="-1" class="text-2xl font-bold wrap-anywhere outline-none">{title}</h1></Card.Title>
		{#if lead}<Card.Description class="wrap-anywhere">{lead}</Card.Description>{/if}
	</Card.Header>
	{#if children || footer}
		<Card.Content class="flex flex-col gap-4">
			{@render children?.()}
			{#if footer}<div data-slot="account-footer" class="text-xs text-muted-foreground">{@render footer()}</div>{/if}
		</Card.Content>
	{/if}
</Card.Root>
