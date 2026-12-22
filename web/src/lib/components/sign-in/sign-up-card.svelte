<script lang="ts">
	import type { Snippet } from "svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import AccountCard from "./account-card.svelte";
	import CheckMail from "./check-mail.svelte";
	import EmailForm from "./email-form.svelte";
	import Field from "./field.svelte";
	import TextLink from "./text-link.svelte";

	/**
	 * The sign-up page's card: a name and an email address, then "Check your email". It asks for no
	 * password: the person chooses it on the page the mailed link opens (`SetPasswordCard`). The
	 * text after sending is the same for a new and a taken address.
	 */
	let {
		title,
		lead,
		onsubmit,
		onresend,
		signInHref,
		forgotHref,
		footer,
		class: className,
	}: {
		title?: string;
		lead?: string;
		/** Registers the address; rejects with the refusal. An empty name is the server's to fill in. */
		onsubmit: (values: { name: string; email: string }) => Promise<unknown>;
		onresend: (email: string) => Promise<unknown>;
		signInHref: string;
		forgotHref?: string;
		footer?: Snippet;
		class?: string;
	} = $props();

	let name = $state("");
	let email = $state("");
	let sent = $state(false);
</script>

<AccountCard
	view={sent ? "sent" : "form"}
	title={sent ? kitText("signin_mail_title") : (title ?? kitText("signin_create"))}
	lead={sent ? kitText("signin_signup_sent", { email }) : (lead ?? kitText("signin_signup_lead"))}
	{footer}
	class={className}
>
	{#if sent}
		<CheckMail onresend={() => onresend(email)} onother={() => (sent = false)} {signInHref} {forgotHref} />
	{:else}
		<EmailForm
			{email}
			submitLabel={kitText("signin_signup_submit")}
			onsubmit={(address) => onsubmit({ name: name.trim(), email: address })}
			onsent={(address) => {
				email = address;
				sent = true;
			}}
		>
			<!-- 200 is `server/account`'s bound; it cuts a longer name. -->
			<Field type="text" name="name" label={kitText("signin_name")} autocomplete="name" maxlength={200} bind:value={name} />
		</EmailForm>
		<div class="text-sm text-muted-foreground"><TextLink href={signInHref}>{kitText("signin_have_account")}</TextLink></div>
	{/if}
</AccountCard>
