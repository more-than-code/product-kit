<script lang="ts">
	import { cn } from "../../utils.js";

	/**
	 * The drag handle on a right-hand drawer's left edge (DD's): pointer drag or ←/→ (Shift for
	 * bigger steps) changes `width`, kept between `min` and `max` (default: the window less 48 px);
	 * `oncommit` runs when a change ends, for the product to save the width where it chooses.
	 * Render it through the kit sheet's `after` snippet and set the drawer's width from `width`.
	 * Hidden below 768 px, where the drawer keeps its own width.
	 */
	let {
		width = $bindable(),
		min = 320,
		max,
		label = "Resize drawer",
		oncommit,
		class: className,
	}: {
		width: number;
		min?: number;
		/** Default: the window's width less 48 px, never below `min`. */
		max?: number;
		label?: string;
		oncommit?: (width: number) => void;
		class?: string;
	} = $props();

	let dragging = $state(false);

	function upper(): number {
		return Math.max(min, max ?? window.innerWidth - 48);
	}

	/** Keeps a width between `min` and `max`, rounded. */
	function clamp(next: number): number {
		if (!Number.isFinite(next)) return width;
		return Math.round(Math.min(Math.max(next, min), upper()));
	}

	function onpointerdown(e: PointerEvent) {
		if (e.button !== 0) return;
		e.preventDefault();
		(e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
		dragging = true;
	}

	function onpointermove(e: PointerEvent) {
		if (dragging) width = clamp(window.innerWidth - e.clientX);
	}

	function onpointerup(e: PointerEvent) {
		if (!dragging) return;
		dragging = false;
		(e.currentTarget as HTMLElement).releasePointerCapture?.(e.pointerId);
		oncommit?.(width);
	}

	function onkeydown(e: KeyboardEvent) {
		const step = e.shiftKey ? 80 : 20;
		if (e.key === "ArrowLeft") width = clamp(width + step);
		else if (e.key === "ArrowRight") width = clamp(width - step);
		else if (e.key === "Home") width = clamp(min);
		else if (e.key === "End") width = clamp(upper());
		else return;
		e.preventDefault();
		oncommit?.(width);
	}
</script>

<!-- A focusable separator is the WAI-ARIA window-splitter pattern. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
	data-slot="sheet-resize"
	role="separator"
	aria-orientation="vertical"
	aria-label={label}
	aria-valuenow={width}
	aria-valuemin={min}
	tabindex="0"
	class={cn(
		"hover:bg-ring/40 focus-visible:bg-ring/60 absolute inset-y-0 left-0 z-10 w-1.5 -translate-x-1/2 cursor-col-resize touch-none outline-none max-md:hidden",
		dragging && "bg-ring/60",
		className,
	)}
	{onpointerdown}
	{onpointermove}
	{onpointerup}
	onpointercancel={onpointerup}
	{onkeydown}
></div>
