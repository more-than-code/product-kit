<script lang="ts">
	import CircleAlert from "@lucide/svelte/icons/circle-alert";
	import RefreshCw from "@lucide/svelte/icons/refresh-cw";
	import * as Alert from "../alert/index.js";
	import { Button } from "../button/index.js";
	import { cn } from "../../utils.js";

	/**
	 * A failed load (DD's), with Briefed's optional Try again: `onretry` may return a promise, and
	 * the button is disabled and its icon spins until it settles.
	 */
	let {
		message,
		title,
		onretry,
		retryLabel = "Try again",
		class: className,
	}: {
		message: string;
		title?: string;
		onretry?: () => unknown;
		retryLabel?: string;
		class?: string;
	} = $props();

	let retrying = $state(false);

	async function retry() {
		retrying = true;
		try {
			await onretry?.();
		} finally {
			retrying = false;
		}
	}
</script>

<Alert.Root data-slot="error-state" variant="destructive" class={cn("my-2", className)}>
	<CircleAlert />
	{#if title}<Alert.Title>{title}</Alert.Title>{/if}
	<Alert.Description class="break-words whitespace-pre-wrap">
		{message}
		{#if onretry}
			<Button variant="outline" size="sm" class="mt-2" disabled={retrying} onclick={retry}>
				<RefreshCw class={cn("size-4", retrying && "animate-spin")} aria-hidden="true" />{retryLabel}
			</Button>
		{/if}
	</Alert.Description>
</Alert.Root>
