<script lang="ts">
	import Star from "@lucide/svelte/icons/star";
	import { Toggle } from "../toggle/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * A star (favourite) button for a row a person can pin. `aria-pressed` carries the state; the
	 * star is filled when on and outlined when off, so the state is not shown by colour alone.
	 * Colours are tokens; a product that wants its own star colour passes a class. The product
	 * stores the star and sets `pressed` back if saving fails. No tooltip: the label is the name.
	 */
	let {
		pressed = $bindable(false),
		onchange,
		labelOff,
		labelOn,
		disabled = false,
		class: className,
	}: {
		pressed?: boolean;
		onchange?: (pressed: boolean) => void;
		/** The accessible name while off. */
		labelOff?: string;
		/** The accessible name while on. */
		labelOn?: string;
		disabled?: boolean;
		class?: string;
	} = $props();
</script>

<Toggle
	bind:pressed
	onPressedChange={(next) => onchange?.(next)}
	{disabled}
	aria-label={pressed ? (labelOn ?? kitText("unstar")) : (labelOff ?? kitText("star"))}
	data-slot="star-toggle"
	class={cn(
		"text-muted-foreground aria-pressed:text-foreground aria-pressed:bg-transparent data-[state=on]:bg-transparent max-sm:size-11",
		className
	)}
>
	<Star class={cn(pressed && "fill-current")} aria-hidden="true" />
</Toggle>
