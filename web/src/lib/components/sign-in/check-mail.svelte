<script lang="ts">
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { createAttempt } from "./attempt.svelte.js";
	import HumanGateBox from "./human-gate-box.svelte";
	import type { HumanGate } from "./human-gate.svelte.js";
	import SubmitButton from "./submit-button.svelte";
	import TextLink from "./text-link.svelte";

	/** What stands under "Check your email": send it again, another address, back to sign in. */
	let {
		gate,
		onresend,
		onother,
		signInHref,
		forgotHref,
	}: {
		/** The card's check that a person is there. */
		gate: HumanGate;
		onresend: (humanToken?: string) => Promise<unknown>;
		/** Back to the form, to correct the address. */
		onother: () => void;
		signInHref?: string;
		forgotHref?: string;
	} = $props();

	const attempt = createAttempt();
	let resent = $state(false);

	async function resend() {
		if (attempt.busy) return;
		resent = false;
		resent = (await attempt.run(() => gate.send(onresend))).ok;
	}
</script>

<p class="text-sm text-muted-foreground">{kitText("signin_mail_hint")}</p>
{#if attempt.error}<Notice tone="error" text={attempt.error} />{/if}
<HumanGateBox {gate} />
<SubmitButton type="button" variant="outline" busy={attempt.busy} onclick={resend}>{kitText("signin_mail_resend")}</SubmitButton>
<!-- Always there, so a screen reader hears the text arrive. -->
<p role="status" data-slot="mail-resent" class="text-sm text-muted-foreground empty:sr-only">{resent ? kitText("signin_mail_resent") : ""}</p>
<div class="flex flex-col items-start gap-2 text-sm text-muted-foreground max-sm:gap-0">
	<TextLink onclick={onother}>{kitText("signin_mail_other")}</TextLink>
	{#if forgotHref}<TextLink href={forgotHref}>{kitText("signin_forgot")}</TextLink>{/if}
	{#if signInHref}<TextLink href={signInHref}>{kitText("signin_back")}</TextLink>{/if}
</div>
