<script lang="ts">
	import type { Snippet } from "svelte";
	import { Button, type ButtonVariant } from "../button/index.js";

	/** The form's button. Busy, it stays focusable (a disabled button drops the focus); the form ignores the press. */
	let {
		busy,
		variant = "default",
		type = "submit",
		href,
		onclick,
		children,
	}: { busy: boolean; variant?: ButtonVariant; type?: "submit" | "button"; href?: string; onclick?: (event: MouseEvent) => void; children: Snippet } = $props();
</script>

<Button {type} {variant} {href} size="lg" class="w-full aria-disabled:opacity-50" aria-disabled={busy || undefined} aria-busy={busy || undefined} {onclick}>
	{@render children()}
</Button>
