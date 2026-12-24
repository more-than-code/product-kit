<script lang="ts" module>
	/** Closes the tip that is open, so a page shows one at a time. */
	let closeOpen: (() => void) | null = null;
</script>

<script lang="ts">
	import type { Snippet } from "svelte";
	import CircleHelp from "@lucide/svelte/icons/circle-help";
	import * as Popover from "../popover/index.js";
	import { buttonVariants } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { HELP_TIP_CLOSED, helpTipNext, type HelpTipEvent } from "./help-tip.js";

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
		class: className,
	}: {
		/** The icon's accessible name, such as "About Installed in". */
		label: string;
		/** The explanation. A line break in it starts a new line. */
		text?: string;
		/** Instead of `text`, when it needs a link or a list. */
		children?: Snippet;
		class?: string;
	} = $props();

	const id = $props.id();
	// Spread because Svelte's types do not know `aria-description` yet. Text kept elsewhere for
	// `aria-describedby` would become part of the heading the icon sits in.
	const description = $derived(children ? {} : { "aria-description": text });
	let tip = $state(HELP_TIP_CLOSED);
	let anchor = $state<HTMLElement | null>(null);
	let leaveTimer: ReturnType<typeof setTimeout> | undefined;

	function send(event: HelpTipEvent) {
		clearTimeout(leaveTimer);
		tip = helpTipNext(tip, event);
		if (tip.open && closeOpen !== dismiss) {
			closeOpen?.();
			closeOpen = dismiss;
		} else if (!tip.open && closeOpen === dismiss) closeOpen = null;
	}
	function dismiss() {
		send("dismiss");
	}
	function hover(event: PointerEvent) {
		if (event.pointerType === "mouse") send("hover");
	}
	// A short wait, so the mouse can move from the icon onto the panel.
	function leaveSoon(event: PointerEvent) {
		if (event.pointerType !== "mouse") return;
		clearTimeout(leaveTimer);
		leaveTimer = setTimeout(() => send("leave"), 150);
	}
	function press(event: Event) {
		event.preventDefault();
		event.stopPropagation();
		send("press");
	}
	$effect(() => () => {
		clearTimeout(leaveTimer);
		if (closeOpen === dismiss) closeOpen = null;
	});
</script>

<Popover.Root bind:open={() => tip.open, (open) => !open && dismiss()}>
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
		onclick={press}
		onkeydown={(event) => (event.key === "Enter" || event.key === " ") && press(event)}
		onpointerenter={hover}
		onpointerleave={leaveSoon}
		onfocus={(event) => event.currentTarget.matches(":focus-visible") && send("focus")}
		onblur={() => send("blur")}
	>
		<CircleHelp class="size-4" aria-hidden="true" />
	</span>
	<Popover.Content
		role="note"
		aria-label={label}
		customAnchor={anchor}
		align="start"
		collisionPadding={16}
		class="text-muted-foreground w-80 max-w-[calc(100vw-2rem)] leading-relaxed"
		trapFocus={false}
		onOpenAutoFocus={(event) => event.preventDefault()}
		onCloseAutoFocus={(event) => event.preventDefault()}
		onInteractOutside={(event) => anchor?.contains(event.target as Node) && event.preventDefault()}
		onpointerenter={hover}
		onpointerleave={leaveSoon}
		data-slot="help-tip-content"
	>
		<!-- The id is here because bits-ui does not put one it is given on the panel. -->
		<div id="{id}-help">
			{#if children}{@render children()}{:else}<p class="whitespace-pre-line">{text}</p>{/if}
		</div>
	</Popover.Content>
</Popover.Root>
