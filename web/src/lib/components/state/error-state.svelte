<script lang="ts">
	import CircleAlert from "@lucide/svelte/icons/circle-alert";
	import RefreshCw from "@lucide/svelte/icons/refresh-cw";
	import * as Alert from "../alert/index.js";
	import { Button } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * A failed load (DD's), with Briefed's optional Try again: `onretry` may return a promise, and
	 * the button is disabled and its icon spins until it settles. Briefed's `details` keep the raw
	 * error behind a closed disclosure, and `variant="default"` draws a calm card instead of a red one.
	 */
	let {
		message,
		title,
		onretry,
		retryLabel,
		details,
		detailsLabel,
		variant = "destructive",
		class: className,
	}: {
		message: string;
		title?: string;
		onretry?: () => unknown;
		retryLabel?: string;
		/** Raw technical detail, shown only when the disclosure is opened. */
		details?: string | null;
		detailsLabel?: string;
		variant?: "destructive" | "default";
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

<Alert.Root data-slot="error-state" {variant} class={cn("my-2", className)}>
	<CircleAlert />
	{#if title}<Alert.Title>{title}</Alert.Title>{/if}
	<Alert.Description class="break-words">
		<div data-slot="error-state-message" class="whitespace-pre-wrap">{message}</div>
		{#if onretry}
			<div class="mt-2">
				<Button variant="outline" size="sm" disabled={retrying} onclick={retry}>
					<RefreshCw class={cn("size-4", retrying && "animate-spin")} aria-hidden="true" />{retryLabel ?? kitText("try_again")}
				</Button>
			</div>
		{/if}
		{#if details}
			<details class="mt-2">
				<summary class="cursor-pointer text-xs">{detailsLabel ?? kitText("technical_details")}</summary>
				<p class="mt-1 font-mono text-xs break-all whitespace-pre-wrap">{details}</p>
			</details>
		{/if}
	</Alert.Description>
</Alert.Root>
