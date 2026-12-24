<script lang="ts">
	import type { Snippet } from "svelte";
	import { Button, type ButtonVariant } from "../button/index.js";
	import { cn } from "../../utils.js";

	/** The form's button. Busy, it stays focusable (a disabled button drops the focus); the form ignores the press. */
	let {
		busy,
		held = false,
		heldBy,
		variant = "default",
		type = "submit",
		href,
		onclick,
		class: className,
		children,
	}: {
		busy: boolean;
		/** Looks off because something else must be done first; the press is still the form's, to say what. */
		held?: boolean;
		/** The id of the text that says what must be done first. */
		heldBy?: string;
		variant?: ButtonVariant;
		type?: "submit" | "button";
		href?: string;
		onclick?: (event: MouseEvent) => void;
		class?: string;
		children: Snippet;
	} = $props();
</script>

<Button {type} {variant} {href} size="lg" class={cn("w-full aria-disabled:opacity-50", className)} aria-disabled={busy || held || undefined} aria-busy={busy || undefined} aria-describedby={held ? heldBy : undefined} {onclick}>
	{@render children()}
</Button>
