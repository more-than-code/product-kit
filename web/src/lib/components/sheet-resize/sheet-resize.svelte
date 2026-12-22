<script lang="ts">
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The drag handle on a right-hand drawer's left edge (DD's): pointer drag or ←/→ (`step` px, or
	 * `largeStep` with Shift) changes `width`, kept between `min` and `max` (default: the window
	 * less 48 px); Home gives the narrowest width and End the widest (the window-splitter rule).
	 * `oncommit` runs when a change ends, for the product to save the width where it chooses.
	 * `onreset` runs on a double-click of the handle, for the product to set its default width and
	 * forget the saved one; without it a double-click does nothing.
	 * Render it through the kit sheet's `after` snippet and set the drawer's width from `width`.
	 * Hidden below 768 px, where the drawer keeps its own width.
	 */
	let {
		width = $bindable(),
		min = 320,
		max,
		label,
		step = 20,
		largeStep = 80,
		oncommit,
		onreset,
		class: className,
	}: {
		width: number;
		min?: number;
		/** Default: the window's width less 48 px, never below `min`. */
		max?: number;
		label?: string;
		/** Pixels an arrow key moves the edge. Default 20. */
		step?: number;
		/** Pixels Shift with an arrow key moves the edge. Default 80. */
		largeStep?: number;
		oncommit?: (width: number) => void;
		/** Called on a double-click of the handle. */
		onreset?: () => void;
		class?: string;
	} = $props();

	let dragging = $state(false);

	function upper(): number {
		return Math.max(min, max ?? window.innerWidth - 48);
	}

	/** The window's width, kept for `aria-valuemax` (undefined until mounted). */
	let windowWidth = $state<number>();
	$effect(() => {
		windowWidth = window.innerWidth;
	});

	/** The upper limit for `aria-valuemax`; follows the window when `max` is not set. */
	const valueMax = $derived(
		max != null ? Math.max(min, max) : windowWidth != null ? Math.max(min, windowWidth - 48) : undefined,
	);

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

	/** Capture lost without a pointerup or pointercancel: end the drag and keep the width reached. */
	function onlostpointercapture() {
		if (!dragging) return;
		dragging = false;
		oncommit?.(width);
	}

	function onkeydown(e: KeyboardEvent) {
		const by = e.shiftKey ? largeStep : step;
		if (e.key === "ArrowLeft") width = clamp(width + by);
		else if (e.key === "ArrowRight") width = clamp(width - by);
		else if (e.key === "Home") width = clamp(min);
		else if (e.key === "End") width = clamp(upper());
		else return;
		e.preventDefault();
		oncommit?.(width);
	}
</script>

<svelte:window onresize={() => (windowWidth = window.innerWidth)} />

<!-- A focusable separator is the WAI-ARIA window-splitter pattern. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
	data-slot="sheet-resize"
	role="separator"
	aria-orientation="vertical"
	aria-label={label ?? kitText("resize_drawer")}
	aria-valuenow={width}
	aria-valuemin={min}
	aria-valuemax={valueMax}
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
	{onlostpointercapture}
	{onkeydown}
	ondblclick={onreset ? () => onreset() : undefined}
></div>
