<script lang="ts">
	import type { Snippet } from "svelte";
	import type { HTMLAttributes } from "svelte/elements";
	import ChevronsUp from "@lucide/svelte/icons/chevrons-up";
	import X from "@lucide/svelte/icons/x";
	import { Button } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * One tip about the product (Tutored's), with the product's own icon. `Notice` reports a state
	 * in a tone; a tip has no tone, and can roll up into another place as well as close.
	 *
	 * The text is always the theme's own text colour; only the icon and the roll-up arrow take the
	 * accent (`warning`). `compact` has no border or background and at most two lines of small text,
	 * for a header bar of fixed height, which paints the background. The product keeps which tip
	 * shows, for how long, and any animation.
	 *
	 * With a `title` it introduces a feature the first time: a heading beside the icon, the text under
	 * it in the muted colour, and `actions` for one or two kit buttons. That card is part of the page, so
	 * it is a region named by its title, not a live message.
	 */
	let {
		icon,
		title,
		level = 2,
		text,
		children,
		actions,
		compact = false,
		onrollup,
		rollUpLabel,
		onclose,
		closeLabel,
		class: className,
		...rest
	}: Omit<HTMLAttributes<HTMLDivElement>, "children" | "onclose" | "title"> & {
		/** Decorative: hidden from screen readers. */
		icon: Snippet;
		text?: string;
		children?: Snippet;
		onclose?: () => void;
		closeLabel?: string;
	} & (
			| {
					title: string;
					/** The heading's level: 2 on the page itself, 3 inside a section with its own `h2`. */
					level?: 2 | 3;
					/** One or two kit `Button`s: the main one, then a `variant="outline"` one. */
					actions?: Snippet;
					compact?: false;
			  }
			| { title?: undefined; level?: undefined; actions?: undefined; compact?: boolean }
		) &
		({ onrollup: () => void; rollUpLabel: string } | { onrollup?: undefined; rollUpLabel?: undefined }) = $props();

	const titleId = $props.id();
</script>

{#snippet mark()}
	<span
		aria-hidden="true"
		class={cn(
			"bg-warning/10 text-warning inline-flex shrink-0 items-center justify-center rounded-full",
			compact ? "size-5 [&_svg]:size-3" : "size-6 [&_svg]:size-3.5"
		)}
	>
		{@render icon()}
	</span>
{/snippet}

{#snippet buttons(place: string)}
	{#if onrollup || onclose}
		<div class={cn("-mr-1 flex shrink-0 items-center", place)}>
			{#if onrollup}
				<Button variant="ghost" size="icon-sm" class="text-warning hover:text-warning" aria-label={rollUpLabel} title={rollUpLabel} onclick={onrollup}>
					<ChevronsUp />
				</Button>
			{/if}
			{#if onclose}
				{@const label = closeLabel ?? kitText("dismiss")}
				<Button variant="ghost" size="icon-sm" aria-label={label} title={label} onclick={onclose}><X /></Button>
			{/if}
		</div>
	{/if}
{/snippet}

{#if title}
	<div
		data-slot="tip-card"
		role="region"
		aria-labelledby={titleId}
		class={cn("bg-card text-card-foreground w-full rounded-xl border px-4 py-3 text-sm/snug", className)}
		{...rest}
	>
		<div class="flex items-start gap-2">
			{@render mark()}
			<svelte:element this={level === 3 ? "h3" : "h2"} id={titleId} data-slot="tip-card-title" class="min-w-0 flex-1 text-base/6 font-semibold wrap-anywhere">{title}</svelte:element>
			<!-- The buttons are taller than the title's line: they reach into the padding, so the card does not grow. -->
			{@render buttons("-my-0.5 max-sm:-my-2.5 max-sm:-mr-2.5")}
		</div>
		{#if text || children}
			<div data-slot="tip-card-text" class="text-muted-foreground mt-1 wrap-anywhere">
				{#if children}{@render children()}{:else}{text}{/if}
			</div>
		{/if}
		{#if actions}
			<!-- Side by side, on two lines when they do not fit; a label wider than the card wraps inside its button. -->
			<div data-slot="tip-card-actions" class="mt-3 flex flex-wrap gap-2 *:h-auto *:max-w-full *:py-1 *:wrap-anywhere *:whitespace-normal sm:*:min-h-8">
				{@render actions()}
			</div>
		{/if}
	</div>
{:else}
	<div
		data-slot="tip-card"
		data-compact={compact || undefined}
		role="status"
		class={cn(
			"flex w-full items-center gap-3",
			compact ? "text-foreground h-full px-3 text-xs/snug" : "bg-card text-card-foreground rounded-xl border px-4 py-3 text-sm/snug",
			className
		)}
		{...rest}
	>
		{@render mark()}
		<div data-slot="tip-card-text" class={cn("min-w-0 flex-1 break-words", compact && "line-clamp-2")}>
			{#if children}{@render children()}{:else}{text}{/if}
		</div>
		{@render buttons("")}
	</div>
{/if}
