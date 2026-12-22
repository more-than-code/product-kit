<script lang="ts" module>
	/** The groups of a Settings page, in the order they stand on it (README, "Settings pages"). */
	export type SettingsKind = "account" | "plan" | "product" | "connections" | "appearance" | "tester" | "about" | "danger";
</script>

<script lang="ts">
	import type { Snippet } from "svelte";
	import { cn } from "../../utils.js";

	/**
	 * One named group of `SettingsRow`s on a Settings page: an `h2`, an optional line under it and the
	 * rows in one card. `kind` says what the group is; the guard's `settings-page` rule reads it to
	 * check the groups' order. `id` is the section's anchor (`/settings#sharing`).
	 */
	let {
		title,
		kind,
		description,
		id,
		children,
		class: className,
	}: {
		title: string;
		kind: SettingsKind;
		description?: string;
		id?: string;
		children: Snippet;
		class?: string;
	} = $props();

	const titleId = $props.id();
</script>

<section {id} data-slot="settings-group" data-kind={kind} aria-labelledby={titleId} class={cn("min-w-0 scroll-mt-20", className)}>
	<h2 id={titleId} class="text-foreground px-1 text-sm font-medium">{title}</h2>
	{#if description}<p class="text-muted-foreground px-1 text-xs">{description}</p>{/if}
	<div data-slot="settings-rows" class="border-border bg-card text-card-foreground divide-border mt-2 divide-y overflow-hidden rounded-lg border">
		{@render children()}
	</div>
</section>
