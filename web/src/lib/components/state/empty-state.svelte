<script lang="ts">
	import type { Snippet } from "svelte";
	import * as Empty from "../empty/index.js";
	import { cn } from "../../utils.js";

	/** An empty list or page (Briefed's shape on the shadcn empty primitive): a dashed card. */
	let {
		title,
		description,
		icon,
		action,
		class: className,
	}: {
		title: string;
		description?: string;
		icon?: Snippet;
		action?: Snippet;
		class?: string;
	} = $props();
</script>

<Empty.Root data-slot="empty-state" class={cn("border-border flex-none gap-0 rounded-lg border border-dashed px-6 py-14", className)}>
	<Empty.Header class="gap-0">
		{#if icon}
			<Empty.Media class="text-muted-foreground mb-3">{@render icon()}</Empty.Media>
		{/if}
		<Empty.Title class="text-foreground text-sm font-medium tracking-normal">{title}</Empty.Title>
		{#if description}
			<Empty.Description class="mt-1 max-w-sm text-sm/normal">{description}</Empty.Description>
		{/if}
	</Empty.Header>
	{#if action}
		<Empty.Content class="mt-5">{@render action()}</Empty.Content>
	{/if}
</Empty.Root>
