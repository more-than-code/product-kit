<script lang="ts">
	import type { Snippet } from "svelte";
	import XIcon from "@lucide/svelte/icons/x";
	import { Dialog as SheetPrimitive } from "bits-ui";
	import * as Sheet from "../sheet/index.js";
	import { Button } from "../button/index.js";

	/**
	 * The phone's bottom sheet: what a menu, a filter row or a small dialog opens as below 640 px.
	 * Full width, at most 85% of the screen, a title and a 44 px close button, content that scrolls
	 * inside, bottom padding for the phone's safe area. Escape, the close button and a tap outside
	 * close it (unless `dismissible` is false), focus stays inside while it is open and returns to
	 * the trigger. Lifted from Deploybot's console (`PhoneSheet`); `trigger` is optional so a
	 * caller can open it from state alone (the kit's Confirm).
	 */
	let {
		open = $bindable(false),
		title,
		titleId,
		titleRef = $bindable(null),
		triggerId,
		triggerClass,
		triggerLabel,
		triggerProps = {},
		trigger,
		lead,
		actions,
		footer,
		children,
		dismissible = true,
		holdOutside = false,
		onOpenChange,
		onOpenAutoFocus,
		onCloseComplete,
	}: {
		open?: boolean;
		title: string;
		titleId?: string;
		/** The title element, for callers that move focus to it. */
		titleRef?: HTMLElement | null;
		triggerId?: string;
		triggerClass?: string;
		/** The trigger's accessible name. */
		triggerLabel?: string;
		/** More attributes for the trigger button (`disabled`, `title`, `data-*`). */
		triggerProps?: Record<string, unknown>;
		/** The trigger's content. Without it there is no trigger: bind `open`. */
		trigger?: Snippet;
		/** Before the title (an avatar). */
		lead?: Snippet;
		/** After the title, left of the close button (Mark all read). */
		actions?: Snippet;
		/** Below the scrolling part, always visible. */
		footer?: Snippet;
		children: Snippet;
		/** False: Escape, a tap outside and the close button do nothing (an action is running). */
		dismissible?: boolean;
		/** True: a tap outside does nothing (the sheet holds text the user typed). */
		holdOutside?: boolean;
		onOpenChange?: (open: boolean) => void;
		onOpenAutoFocus?: (event: Event) => void;
		/** Runs once the sheet has finished closing: the moment to open a dialog chosen in it. */
		onCloseComplete?: () => void;
	} = $props();
</script>

<Sheet.Root
	bind:open
	{onOpenChange}
	onOpenChangeComplete={(isOpen) => {
		if (!isOpen) onCloseComplete?.();
	}}
>
	{#if trigger}
		<Sheet.Trigger {...triggerProps} id={triggerId} class={triggerClass} aria-label={triggerLabel}>
			{@render trigger()}
		</Sheet.Trigger>
	{/if}
	<Sheet.Content
		side="bottom"
		showCloseButton={false}
		data-phone-sheet
		class="max-h-[85dvh] gap-0 rounded-t-2xl pb-[env(safe-area-inset-bottom)]"
		aria-labelledby={titleId}
		escapeKeydownBehavior={dismissible ? "close" : "ignore"}
		interactOutsideBehavior={dismissible && !holdOutside ? "close" : "ignore"}
		{onOpenAutoFocus}
	>
		<Sheet.Header class="flex-row items-center gap-3 pr-2">
			{@render lead?.()}
			<Sheet.Title id={titleId} tabindex={-1} bind:ref={titleRef} class="min-w-0 flex-1 text-base break-words">{title}</Sheet.Title>
			{@render actions?.()}
			<SheetPrimitive.Close data-slot="sheet-close" disabled={!dismissible}>
				{#snippet child({ props })}
					<Button variant="ghost" size="icon" class="size-11 shrink-0" {...props}>
						<XIcon />
						<span class="sr-only">Close</span>
					</Button>
				{/snippet}
			</SheetPrimitive.Close>
		</Sheet.Header>
		<div class="flex min-h-0 flex-col overflow-y-auto px-2 pb-3">
			{@render children()}
		</div>
		{@render footer?.()}
	</Sheet.Content>
</Sheet.Root>
