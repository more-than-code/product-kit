<script lang="ts">
	import MessageSquare from "@lucide/svelte/icons/message-square";
	import { Button } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";

	/** The comments of one line or field, in a small button beside it, with how many are open. */
	let {
		line,
		count = 0,
		pressed,
		onclick,
		class: className,
	}: {
		/** The line's name, for a screen reader: "Scene 2, opening". */
		line: string;
		/** `comments.openOn(anchor)`. */
		count?: number;
		/** The panel shows this line's comments. */
		pressed?: boolean;
		onclick: () => void;
		class?: string;
	} = $props();
</script>

<Button
	variant="ghost"
	size="sm"
	data-slot="comment-button"
	aria-pressed={pressed}
	aria-label={count > 0 ? kitText("comment_count", { line, count }) : kitText("comment_on", { line })}
	class={cn("text-muted-foreground aria-pressed:bg-muted aria-pressed:text-foreground min-w-7 px-1.5 max-sm:min-w-11", className)}
	{onclick}
>
	<MessageSquare aria-hidden="true" />
	{#if count > 0}<span class="text-foreground tabular-nums">{count}</span>{/if}
</Button>
