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
	 */
	let {
		icon,
		text,
		children,
		compact = false,
		onrollup,
		rollUpLabel,
		onclose,
		closeLabel,
		class: className,
		...rest
	}: Omit<HTMLAttributes<HTMLDivElement>, "children" | "onclose"> & {
		/** Decorative: hidden from screen readers. */
		icon: Snippet;
		text?: string;
		children?: Snippet;
		compact?: boolean;
		onclose?: () => void;
		closeLabel?: string;
	} & ({ onrollup: () => void; rollUpLabel: string } | { onrollup?: undefined; rollUpLabel?: undefined }) = $props();
</script>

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
	<span
		aria-hidden="true"
		class={cn(
			"bg-warning/10 text-warning inline-flex shrink-0 items-center justify-center rounded-full",
			compact ? "size-5 [&_svg]:size-3" : "size-6 [&_svg]:size-3.5"
		)}
	>
		{@render icon()}
	</span>
	<div data-slot="tip-card-text" class={cn("min-w-0 flex-1 break-words", compact && "line-clamp-2")}>
		{#if children}{@render children()}{:else}{text}{/if}
	</div>
	{#if onrollup || onclose}
		<div class="-mr-1 flex shrink-0 items-center">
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
</div>
