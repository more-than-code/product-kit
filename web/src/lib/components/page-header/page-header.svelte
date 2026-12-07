<script lang="ts">
	import type { Snippet } from "svelte";
	import { cn } from "../../utils.js";

	/**
	 * A page's heading block: Deploybot's layout with DD's slots. `before` holds breadcrumbs, `help`
	 * sits beside the title (a help tip), `meta` is a count such as "42 defects", `actions` are the
	 * buttons on the right, and `children` a filter row under it. Breadcrumbs and the help tip are
	 * the product's own components passed into the slots.
	 */
	let {
		title,
		headingId,
		subtitle,
		meta,
		before,
		help,
		actions,
		children,
		class: className,
	}: {
		title: string;
		headingId?: string;
		subtitle?: string;
		meta?: string;
		before?: Snippet;
		help?: Snippet;
		actions?: Snippet;
		children?: Snippet;
		class?: string;
	} = $props();
</script>

<header data-slot="page-header" class={cn("mb-6 flex min-w-0 flex-col gap-3", className)}>
	{@render before?.()}
	<div class="flex min-w-0 flex-wrap items-start justify-between gap-3">
		<div class="min-w-0">
			<div class="flex min-w-0 items-center gap-1">
				<h1 id={headingId} class="text-2xl font-semibold tracking-tight break-words">{title}</h1>
				{@render help?.()}
			</div>
			{#if subtitle}
				<p class="text-muted-foreground text-sm">{subtitle}</p>
			{/if}
		</div>
		{#if meta || actions}
			<div class="flex flex-wrap items-center gap-2">
				{#if meta}<span class="text-muted-foreground text-sm" data-slot="page-header-meta">{meta}</span>{/if}
				{@render actions?.()}
			</div>
		{/if}
	</div>
	{#if children}
		<div class="flex flex-wrap items-center gap-2">{@render children()}</div>
	{/if}
</header>
