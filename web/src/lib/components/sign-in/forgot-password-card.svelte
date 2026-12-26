<script lang="ts">
	import type { Snippet } from "svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import AccountCard from "./account-card.svelte";
	import CheckMail from "./check-mail.svelte";
	import EmailForm from "./email-form.svelte";
	import { createHumanGate, type HumanCheckOptions } from "./human-gate.svelte.js";
	import TextLink from "./text-link.svelte";

	/** The forgot-password page's card: an email address, then "Check your email", which never says whether it has an account. */
	let {
		title,
		lead,
		humanCheck,
		onsubmit,
		signInHref,
		footer,
		class: className,
	}: {
		title?: string;
		lead?: string;
		/** The check that a person is there, for when the server asks for one on a busy day. Without it none shows. */
		humanCheck?: HumanCheckOptions;
		/** Asks for the reset mail, the first time and for Send again; rejects with the refusal. The token comes with a passed check, for `account.WithHumanToken`. */
		onsubmit: (email: string, humanToken?: string) => Promise<unknown>;
		signInHref: string;
		footer?: Snippet;
		class?: string;
	} = $props();

	const gate = createHumanGate(() => humanCheck, "reset");
	let email = $state("");
	let sent = $state(false);
</script>

<AccountCard
	view={sent ? "sent" : "form"}
	title={sent ? kitText("signin_mail_title") : (title ?? kitText("signin_forgot_title"))}
	lead={sent ? kitText("signin_forgot_sent", { email }) : (lead ?? kitText("signin_forgot_lead"))}
	{footer}
	class={className}
>
	{#if sent}
		<CheckMail {gate} onresend={(token) => (token ? onsubmit(email, token) : onsubmit(email))} onother={() => (sent = false)} {signInHref} />
	{:else}
		<EmailForm
			{email}
			{gate}
			submitLabel={kitText("signin_send_link")}
			{onsubmit}
			onsent={(address) => {
				email = address;
				sent = true;
			}}
		/>
		<div class="text-sm text-muted-foreground"><TextLink href={signInHref}>{kitText("signin_back")}</TextLink></div>
	{/if}
</AccountCard>
