<script lang="ts">
	import type { Snippet } from "svelte";
	import type { HTMLAttributes } from "svelte/elements";
	import { cn } from "../../utils.js";
	import { isInFrame } from "../app-shell/frame.js";

	/**
	 * A page's content column: the one place that sets how wide a page is, with the space at its
	 * sides, top and bottom, so every page of a product lines up (README, "Page width"). It fills the
	 * room it has up to `width`. Inside `AppShell`, which has the space already, it adds only the width.
	 */
	let {
		width = "page",
		class: className,
		children,
		...rest
	}: Omit<HTMLAttributes<HTMLDivElement>, "class"> & {
		/** `page` 768 px, `wide` 1152 px (side panels, a document, a table), `narrow` 448 px (sign-in, consent). */
		width?: "page" | "wide" | "narrow";
		/** For the page's own layout, and other space: `flex h-full flex-col`, `py-3` for a bar that lines up with the page. */
		class?: string;
		children: Snippet;
	} = $props();

	const space = isInFrame() ? "" : "px-4 pt-6 pb-10";
	const WIDTH = { page: "max-w-3xl", wide: "max-w-6xl", narrow: "max-w-md" } as const;
</script>

<div
	data-slot="page-body"
	{...rest}
	class={cn("mx-auto w-full min-w-0", space, WIDTH[width], className)}
>
	{@render children()}
</div>
