<script lang="ts">
	import { Button } from "../button/index.js";
	import * as Card from "../card/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The card a consent page shows when the request can't be used (Briefed's and Tutored's):
	 * expired, already used, failed or not valid. The product picks the words; Try again is shown
	 * only with `retryHref`.
	 */
	let {
		title,
		message,
		retryHref,
		retryLabel,
		homeHref,
		homeLabel,
		class: className,
	}: {
		title: string;
		message: string;
		retryHref?: string;
		retryLabel?: string;
		homeHref: string;
		homeLabel: string;
		class?: string;
	} = $props();
</script>

<Card.Root data-slot="consent-unavailable" class={cn("w-full", className)}>
	<Card.Header>
		<Card.Title><h1 class="text-2xl font-bold break-words">{title}</h1></Card.Title>
	</Card.Header>
	<Card.Content class="flex flex-col gap-4">
		<p class="text-sm break-words text-muted-foreground">{message}</p>
		<div class="flex flex-col gap-2 sm:flex-row">
			{#if retryHref}<Button href={retryHref} class="w-full sm:w-auto">{retryLabel ?? kitText("try_again")}</Button>{/if}
			<Button href={homeHref} variant={retryHref ? "outline" : "default"} class="w-full sm:w-auto">{homeLabel}</Button>
		</div>
	</Card.Content>
</Card.Root>
