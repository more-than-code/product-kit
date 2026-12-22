<script lang="ts">
	import type { HTMLAttributes } from "svelte/elements";
	import { cn } from "../../utils.js";

	/**
	 * What an agent is doing, on one line whose words change in place: never a list of what it did.
	 * The product shows it while a turn runs and takes it away when the turn ends.
	 *
	 * The same action twice in a row changes nothing on the page, so a screen reader hears it once.
	 */
	let {
		action,
		idle,
		class: className,
		...rest
	}: Omit<HTMLAttributes<HTMLParagraphElement>, "children"> & {
		/** The current action, such as `currentAction(parts, label)`. */
		action?: string;
		/** The words when there is no action to name, such as "Briefed is responding…". */
		idle: string;
	} = $props();
</script>

<p
	data-slot="agent-progress"
	role="status"
	class={cn("text-muted-foreground flex min-w-0 items-center gap-2 text-xs", className)}
	{...rest}
>
	<span aria-hidden="true" class="size-1.5 shrink-0 rounded-full bg-current motion-safe:animate-pulse"></span>
	<span class="truncate">{action || idle}</span>
</p>
