<script lang="ts">
	import type { Snippet } from "svelte";
	import * as Popover from "../popover/index.js";
	import { cn } from "../../utils.js";
	import type { TipControl } from "./tip-control.svelte.js";

	/** The panel `HelpTip` and `ClampText` open beside `anchor`. It never takes the focus. */
	let {
		tip,
		anchor,
		id,
		label,
		text,
		children,
		slot,
		class: className,
	}: {
		tip: TipControl;
		anchor: HTMLElement | null;
		/** On the content, for the trigger's `aria-controls`. */
		id: string;
		label?: string;
		text: string;
		children?: Snippet;
		slot: string;
		class?: string;
	} = $props();
</script>

<Popover.Root bind:open={() => tip.open, (open) => !open && tip.dismiss()}>
	<Popover.Content
		role="note"
		aria-label={label}
		customAnchor={anchor}
		align="start"
		collisionPadding={16}
		class={cn("text-muted-foreground w-80 max-w-[calc(100vw-2rem)] leading-relaxed", className)}
		trapFocus={false}
		onOpenAutoFocus={(event) => event.preventDefault()}
		onCloseAutoFocus={(event) => event.preventDefault()}
		onInteractOutside={(event) => anchor?.contains(event.target as Node) && event.preventDefault()}
		onpointerenter={tip.enter}
		onpointerleave={tip.leave}
		data-slot={slot}
	>
		<!-- The id is here because bits-ui does not put one it is given on the panel. -->
		<div {id}>
			{#if children}{@render children()}{:else}<p class="whitespace-pre-line">{text}</p>{/if}
		</div>
	</Popover.Content>
</Popover.Root>
