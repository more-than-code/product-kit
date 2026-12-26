<script lang="ts">
	import { tick, untrack, type Snippet } from "svelte";
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { createAttempt, looksLikeEmail } from "./attempt.svelte.js";
	import Field from "./field.svelte";
	import HumanGateBox from "./human-gate-box.svelte";
	import type { HumanGate } from "./human-gate.svelte.js";
	import SubmitButton from "./submit-button.svelte";

	/** A form that ends in "check your email": the address, what stands above it, and one button. */
	let {
		email: first = "",
		attempt: shared,
		held = false,
		heldBy,
		onheld,
		gate,
		submitLabel,
		onsubmit,
		onsent,
		children,
	}: {
		email?: string;
		/** The card's own, when it has other ways in beside the form; then the card shows the refusal. */
		attempt?: ReturnType<typeof createAttempt>;
		/** Something above the form must be done first: the button looks off, and sending calls `onheld`. */
		held?: boolean;
		/** The id of the text that says what. */
		heldBy?: string;
		onheld?: () => void;
		/** The card's check that a person is there. */
		gate: HumanGate;
		submitLabel: string;
		onsubmit: (email: string, humanToken?: string) => Promise<unknown>;
		onsent: (email: string) => void;
		/** Fields above the address. */
		children?: Snippet;
	} = $props();

	const attempt = untrack(() => shared) ?? createAttempt();
	let email = $state(untrack(() => first));
	let badEmail = $state(false);
	let field = $state<HTMLInputElement | null>(null);
	/** The address that goes out. */
	let address = "";

	/** Takes the form as it stands now, or says what is wrong with it. */
	function ready(): boolean {
		address = email.trim();
		badEmail = !looksLikeEmail(address);
		if (held) onheld?.(); // It stands above, so it takes the focus; a bad address is marked too.
		else if (badEmail) void tick().then(() => field?.focus()); // So the field names its error when it gets the focus.
		return !held && !badEmail;
	}

	/** The form stays open while the check waits, so what goes out is read again after it. */
	function stillReady(): boolean {
		if (ready()) return true;
		attempt.release();
		return false;
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (attempt.busy) return;
		attempt.clear();
		if (!ready()) return;
		if ((await attempt.run(() => gate.send((token) => (token ? onsubmit(address, token) : onsubmit(address)), stillReady))).ok) onsent(address);
	}
</script>

<!-- POST: sent before the page's script runs, nothing typed ends up in the address. -->
<form method="POST" novalidate class="flex flex-col gap-4" onsubmit={submit}>
	{#if !shared && attempt.error}<Notice tone="error" text={attempt.error} />{/if}
	{@render children?.()}
	<Field type="email" name="email" label={kitText("signin_email")} autocomplete="email" bind:value={email} bind:ref={field} error={badEmail ? kitText("signin_error_email") : ""} />
	<HumanGateBox {gate} />
	<SubmitButton busy={attempt.busy} {held} {heldBy}>{submitLabel}</SubmitButton>
</form>
