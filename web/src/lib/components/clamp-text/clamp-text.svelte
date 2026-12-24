<script lang="ts">
	import { untrack } from "svelte";
	import { TipControl } from "../help-tip/tip-control.svelte.js";
	import TipPanel from "../help-tip/tip-panel.svelte";
	import { cn } from "../../utils.js";

	/**
	 * A description in a table row: two lines at most, then "…", so the rows stay even. From 640 px a
	 * shorter text keeps the height of two lines too. When the text is really cut, resting the mouse
	 * on it or focusing it with the keyboard shows all of it, and a click, a tap, Enter or Space
	 * keeps it open, as in `HelpTip`. In a row that opens on click (`DataTable`'s `onrowclick`) a
	 * click or a tap opens the row instead, so what it opens has to show the whole text.
	 */
	let {
		text,
		class: className,
	}: {
		text: string;
		/** On the text: its size and colour. `sm:min-h-0` drops the room kept for a second line. */
		class?: string;
	} = $props();

	const id = $props.id();
	// The wait keeps tips from flashing while the mouse crosses the table.
	const tip = new TipControl(300);
	let anchor = $state<HTMLElement | null>(null);
	let line = $state<HTMLElement | null>(null);
	let cut = $state(false);

	function measure() {
		// A few pixels over is a tight line height, not a hidden line.
		cut = line !== null && line.scrollHeight - line.clientHeight > 4;
		if (!cut && tip.open) tip.dismiss();
	}
	$effect(() => {
		// A new text can be cut in a box of the same size, which the observer does not report.
		void text;
		untrack(measure);
	});
	$effect(() => {
		if (!line) return;
		const observer = new ResizeObserver(measure);
		observer.observe(line);
		// A web font that arrives late can add a line without changing the size of the cut box.
		const fonts = document.fonts as FontFaceSet | undefined;
		fonts?.addEventListener("loadingdone", measure);
		return () => {
			observer.disconnect();
			fonts?.removeEventListener("loadingdone", measure);
		};
	});

	function click(event: MouseEvent) {
		if ((event.currentTarget as Element).closest("[data-opens-row]")) tip.dismiss();
		else tip.press(event);
	}
	const trigger = $derived(
		cut
			? {
					role: "button",
					tabindex: 0,
					"aria-expanded": tip.open,
					"aria-controls": tip.open ? `${id}-text` : undefined,
					onclick: click,
					onkeydown: tip.pressKey,
					onpointerenter: tip.enter,
					onpointerleave: tip.leave,
					onfocus: tip.focus,
					onblur: tip.blur,
				}
			: {}
	);
</script>

<!-- Two elements: the hidden lines would show in the padding or extra height of the one that is cut. -->
<span
	bind:this={anchor}
	data-slot="clamp-text"
	data-cut={cut ? "" : undefined}
	data-text={text}
	class={cn(
		"block w-full min-w-0",
		// The text can break anywhere, so alone it lets a full table squeeze its column to a letter. This
		// invisible line of the same text, no height, keeps the column as wide as the text, up to 14rem.
		"sm:after:invisible sm:after:block sm:after:h-0 sm:after:max-w-56 sm:after:overflow-hidden sm:after:whitespace-nowrap sm:after:content-[attr(data-text)]",
		cut &&
			"focus-visible:outline-ring cursor-pointer rounded-sm focus-visible:outline-2 max-sm:flex max-sm:min-h-11 max-sm:flex-col max-sm:justify-center"
	)}
	{...trigger}
>
	<!-- A short text alone in its cell sits in the middle, level with the row's other cells. -->
	<span
		bind:this={line}
		class={cn("line-clamp-2 text-sm whitespace-normal wrap-anywhere sm:min-h-[2lh]", !cut && "[:only-child>&]:content-center", className)}
		>{text}</span
	>
</span>
{#if cut}
	<TipPanel {tip} {anchor} id="{id}-text" {text} slot="clamp-text-content" class="max-h-(--bits-popover-content-available-height) w-96 overflow-y-auto wrap-anywhere" />
{/if}
