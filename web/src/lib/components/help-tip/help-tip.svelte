<script lang="ts">
	import type { Snippet } from "svelte";
	import CircleHelp from "@lucide/svelte/icons/circle-help";
	import { buttonVariants } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { TipControl } from "./tip-control.svelte.js";
	import TipPanel from "./tip-panel.svelte";

	/**
	 * The help icon beside a title, a field or a table heading that holds its explanation. Hover or
	 * keyboard focus shows it; a click, a tap, Enter or Space pins it open until a second press,
	 * Escape or a press outside. `Tooltip` is for a control's name: it does not open by tap. Lifted
	 * from Defect Drainer's console (`HelpTip`).
	 */
	let {
		label,
		text = "",
		children,
		icon,
		class: className,
	}: {
		/** The icon's accessible name, such as "About Installed in". */
		label: string;
		/** The explanation. A line break in it starts a new line. */
		text?: string;
		/** Instead of `text`, when it needs a link or a list. */
		children?: Snippet;
		/** Instead of the question mark, a 16 px icon with `aria-hidden`. */
		icon?: Snippet;
		class?: string;
	} = $props();

	const id = $props.id();
	// Spread because Svelte's types do not know `aria-description` yet. Text kept elsewhere for
	// `aria-describedby` would become part of the heading the icon sits in.
	const description = $derived(children ? {} : { "aria-description": text });
	const tip = new TipControl();
	let anchor = $state<HTMLElement | null>(null);
</script>

<!-- A span, not a button: a disabled fieldset would disable a real button, and help must stay
     readable there. Its words are its description too, so a screen reader reads them on focus. -->
<span
	bind:this={anchor}
	role="button"
	tabindex="0"
	data-slot="help-tip"
	class={cn(
		buttonVariants({ variant: "ghost", size: "icon-xs" }),
		"text-muted-foreground hover:text-foreground cursor-pointer align-middle",
		className
	)}
	aria-label={label}
	{...description}
	aria-describedby={children && tip.open ? `${id}-help` : undefined}
	aria-expanded={tip.open}
	aria-controls={tip.open ? `${id}-help` : undefined}
	onclick={tip.press}
	onkeydown={tip.pressKey}
	onpointerenter={tip.enter}
	onpointerleave={tip.leave}
	onfocus={tip.focus}
	onblur={tip.blur}
>
	{#if icon}{@render icon()}{:else}<CircleHelp class="size-4" aria-hidden="true" />{/if}
</span>
<TipPanel {tip} {anchor} id="{id}-help" {label} {text} {children} slot="help-tip-content" />
