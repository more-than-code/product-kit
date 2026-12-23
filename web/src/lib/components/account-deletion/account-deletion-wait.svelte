<script lang="ts">
	import type { Snippet } from "svelte";
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import AccountCard from "../sign-in/account-card.svelte";
	import { createAttempt } from "../sign-in/attempt.svelte.js";
	import SubmitButton from "../sign-in/submit-button.svelte";
	import { dayAndTime } from "./deletion.js";

	/**
	 * The one page a person sees after signing in to an account that waits to be deleted: the date, and
	 * keep it or sign out. The product shows it in place of every page while the API answers
	 * `account_leaving`. Lifted from Tutored.
	 */
	let {
		deletionAt,
		onkeep,
		onsignout,
		formatDate = dayAndTime,
		footer,
		class: className,
	}: {
		/** `deletion_at` of the refusal. */
		deletionAt: string;
		/** Keeps the account, then loads the app again. The card stays busy until it is gone. */
		onkeep: () => Promise<unknown>;
		onsignout: () => Promise<unknown>;
		/** The date and time in the person's own format. */
		formatDate?: (iso: string) => string;
		footer?: Snippet;
		class?: string;
	} = $props();

	const attempt = createAttempt();
	const started = $derived(attempt.code === "deletion_started");
	const run = (call: () => Promise<unknown>) => void (attempt.busy || attempt.run(call, true));
</script>

<svelte:window onpageshow={(event) => event.persisted && attempt.release()} />

<AccountCard view="wait" title={kitText("deletion_scheduled_title", { date: formatDate(deletionAt) })} lead={started ? undefined : kitText("deletion_wait_lead")} {footer} class={className}>
	{#if attempt.error}<Notice tone="error" text={attempt.error} />{/if}
	{#if !started}<SubmitButton type="button" busy={attempt.busy} onclick={() => run(onkeep)}>{kitText("deletion_keep")}</SubmitButton>{/if}
	<SubmitButton type="button" variant="outline" busy={attempt.busy} onclick={() => run(onsignout)}>{kitText("sign_out")}</SubmitButton>
</AccountCard>
