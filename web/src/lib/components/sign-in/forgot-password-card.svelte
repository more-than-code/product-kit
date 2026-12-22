<script lang="ts">
	import type { Snippet } from "svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import AccountCard from "./account-card.svelte";
	import CheckMail from "./check-mail.svelte";
	import EmailForm from "./email-form.svelte";
	import TextLink from "./text-link.svelte";

	/** The forgot-password page's card: an email address, then "Check your email", which never says whether it has an account. */
	let {
		title,
		lead,
		onsubmit,
		signInHref,
		footer,
		class: className,
	}: {
		title?: string;
		lead?: string;
		/** Asks for the reset mail, the first time and for Send again; rejects with the refusal. */
		onsubmit: (email: string) => Promise<unknown>;
		signInHref: string;
		footer?: Snippet;
		class?: string;
	} = $props();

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
		<CheckMail onresend={() => onsubmit(email)} onother={() => (sent = false)} {signInHref} />
	{:else}
		<EmailForm
			{email}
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
