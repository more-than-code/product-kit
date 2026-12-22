<script lang="ts">
	import type { HTMLAttributes } from "svelte/elements";
	import { cn } from "../../utils.js";
	import { elapsedText } from "./elapsed.js";

	/**
	 * What an agent is doing: moving dots, the action and the time so far, on one line whose words
	 * change in place, never a list of what it did. It goes last in the reply, right under the text
	 * the agent has written so far, or first when there is none yet. The product shows it while a
	 * turn runs and takes it away when the turn ends.
	 *
	 * The same action twice in a row changes nothing but the time, and the time is hidden from screen
	 * readers, so one hears each action once.
	 */
	let {
		action,
		idle,
		since,
		class: className,
		...rest
	}: Omit<HTMLAttributes<HTMLParagraphElement>, "children"> & {
		/** The current action, such as `currentAction(parts, label)`. */
		action?: string;
		/** The words when there is no action to name, such as "Responding". */
		idle: string;
		/** When the turn began, in ms (`Date.now()`); by default, when the line appeared. */
		since?: number;
	} = $props();

	const appeared = Date.now();
	let now = $state(appeared);
	$effect(() => {
		const timer = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(timer);
	});
</script>

<p
	data-slot="agent-progress"
	role="status"
	class={cn("text-muted-foreground flex min-w-0 items-center gap-3 text-sm", className)}
	{...rest}
>
	<span aria-hidden="true" class="flex shrink-0 items-center gap-1">
		{#each ["", "[animation-delay:200ms]", "[animation-delay:400ms]"] as delay (delay)}
			<span class={cn("bg-primary size-1 rounded-full motion-safe:animate-pulse", delay)}></span>
		{/each}
	</span>
	<span class="flex min-w-0 gap-2">
		<span data-slot="agent-progress-action" class="truncate">{action || idle}</span>
		<span data-slot="agent-progress-time" aria-hidden="true" class="shrink-0 tabular-nums">{elapsedText(now - (since ?? appeared))}</span>
	</span>
</p>
