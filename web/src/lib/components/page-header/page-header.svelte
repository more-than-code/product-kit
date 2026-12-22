<script lang="ts">
	import type { Snippet } from "svelte";
	import { cn } from "../../utils.js";

	/**
	 * A page's heading block: Deploybot's layout with DD's slots. `before` holds breadcrumbs, `help`
	 * sits beside the title (a help tip), `meta` is a count such as "42 defects", `actions` are the
	 * buttons on the right, and `children` a filter row under it. Breadcrumbs and the help tip are
	 * the product's own components passed into the slots. With `level={2}` it is a section's header: an
	 * `h2` in smaller type with the same slots, so a section's actions sit beside its title, above
	 * its list (README, "Page layout").
	 */
	let {
		title,
		headingId,
		level = 1,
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
		/** 2 for the header of one section of a page. */
		level?: 1 | 2;
		subtitle?: string;
		meta?: string;
		before?: Snippet;
		help?: Snippet;
		actions?: Snippet;
		children?: Snippet;
		class?: string;
	} = $props();
</script>

<header data-slot="page-header" class={cn(level === 2 ? "mb-3" : "mb-6", "flex min-w-0 flex-col gap-3", className)}>
	{@render before?.()}
	<div class="flex min-w-0 flex-wrap items-start justify-between gap-3">
		<!-- From 640 px the title block takes the room beside the actions and wraps in it (from 16 rem up), so a long subtitle never pushes them under it. -->
		<div class="min-w-0 sm:flex-[1_1_16rem]">
			<div class="flex min-w-0 items-center gap-1">
				<svelte:element
					this={level === 2 ? "h2" : "h1"}
					id={headingId}
					class={cn("min-w-0 font-semibold tracking-tight break-words", level === 2 ? "text-base" : "text-2xl")}>{title}</svelte:element
				>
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
