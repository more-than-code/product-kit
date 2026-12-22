<script lang="ts">
	import type { Snippet } from "svelte";
	import type { HTMLAttributes } from "svelte/elements";
	import ChevronRight from "@lucide/svelte/icons/chevron-right";
	import { cn } from "../../utils.js";

	/**
	 * One row of a `SettingsGroup`, and one of three things: a link to a second page (`href`, the whole
	 * row is the link), a control that saves when changed (`control`), or a line of information.
	 * `description` is the second line: on a link row, the value now ("3 devices"). `error` says in
	 * the row that a change was not saved. Other attributes go on the row itself, the `<a>` of a link row.
	 *
	 * The `control` snippet gets the `id` and `aria-*` that tie a switch or select to the row's text, so
	 * a press on the text works the control: spread them on it. A button keeps its own name: don't.
	 */
	type ControlProps = { id: string; "aria-labelledby": string; "aria-describedby": string | undefined };

	let {
		title,
		description,
		href,
		control,
		leading,
		trailing,
		error,
		class: className,
		...rest
	}: Omit<HTMLAttributes<HTMLElement>, "title" | "children"> & {
		title: string;
		description?: string;
		/** Before the text, such as an avatar. */
		leading?: Snippet;
		/** After the text: an unread dot, a badge, a version. */
		trailing?: Snippet;
		error?: string;
	} & ({ href: string; target?: string; rel?: string; control?: never } | { href?: undefined; control?: Snippet<[ControlProps]> }) = $props();

	const uid = $props.id();
	const controlProps: ControlProps = $derived({
		id: `${uid}-control`,
		"aria-labelledby": `${uid}-title`,
		"aria-describedby": [description && `${uid}-description`, error && `${uid}-error`].filter(Boolean).join(" ") || undefined,
	});
	const ROW = "flex min-h-11 min-w-0 items-center gap-3 px-4 py-3 text-left";
</script>

{#snippet text()}
	<span id="{uid}-title" class="block text-sm wrap-anywhere">{title}</span>
	{#if description}<span id="{uid}-description" class="text-muted-foreground block text-xs wrap-anywhere">{description}</span>{/if}
{/snippet}

{#snippet body()}
	{@render leading?.()}
	<!-- The text wraps beside a small control; a wide one moves under it when less than 9 rem is left. -->
	<span class="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-2">
		<span class="min-w-0 flex-[1_1_9rem]">
			{#if control}
				<label for={controlProps.id} class="block">{@render text()}</label>
			{:else}
				{@render text()}
			{/if}
			{#if error}<span id="{uid}-error" role="alert" class="text-destructive block text-xs wrap-anywhere">{error}</span>{/if}
		</span>
		{#if control}<span class="flex max-w-full items-center gap-2">{@render control(controlProps)}</span>{/if}
	</span>
	{@render trailing?.()}
{/snippet}

{#if href !== undefined}
	<a
		{href}
		data-slot="settings-row"
		class={cn(ROW, "hover:bg-muted/50 focus-visible:ring-ring/50 transition-colors outline-none focus-visible:ring-[3px] focus-visible:ring-inset", className)}
		{...rest}
	>
		{@render body()}
		<ChevronRight class="text-muted-foreground size-4 shrink-0" aria-hidden="true" />
	</a>
{:else}
	<div data-slot="settings-row" class={cn(ROW, className)} {...rest}>
		{@render body()}
	</div>
{/if}
