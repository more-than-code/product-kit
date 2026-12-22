<script lang="ts">
	import { tick, untrack, type Snippet } from "svelte";
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { createAttempt, looksLikeEmail } from "./attempt.svelte.js";
	import Field from "./field.svelte";
	import SubmitButton from "./submit-button.svelte";

	/** A form that ends in "check your email": the address, what stands above it, and one button. */
	let {
		email: first = "",
		submitLabel,
		onsubmit,
		onsent,
		children,
	}: {
		email?: string;
		submitLabel: string;
		onsubmit: (email: string) => Promise<unknown>;
		onsent: (email: string) => void;
		/** Fields above the address. */
		children?: Snippet;
	} = $props();

	const attempt = createAttempt();
	let email = $state(untrack(() => first));
	let badEmail = $state(false);
	let field = $state<HTMLInputElement | null>(null);

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (attempt.busy) return;
		attempt.clear();
		const address = email.trim();
		badEmail = !looksLikeEmail(address);
		if (badEmail) {
			await tick(); // So the field names its error when it gets the focus.
			field?.focus();
			return;
		}
		if ((await attempt.run(() => onsubmit(address))).ok) onsent(address);
	}
</script>

<!-- POST: sent before the page's script runs, nothing typed ends up in the address. -->
<form method="POST" novalidate class="flex flex-col gap-4" onsubmit={submit}>
	{#if attempt.error}<Notice tone="error" text={attempt.error} />{/if}
	{@render children?.()}
	<Field type="email" name="email" label={kitText("signin_email")} autocomplete="email" bind:value={email} bind:ref={field} error={badEmail ? kitText("signin_error_email") : ""} />
	<SubmitButton busy={attempt.busy}>{submitLabel}</SubmitButton>
</form>
