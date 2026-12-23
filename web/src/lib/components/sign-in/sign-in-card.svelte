<script lang="ts" module>
	/** The sign-in methods the server has on. */
	export type SignInMethods = { email: boolean; google: boolean; github?: boolean };
</script>

<script lang="ts">
	import { tick, type Snippet } from "svelte";
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import AccountCard from "./account-card.svelte";
	import { accountErrorText } from "./answer.js";
	import { createAttempt, looksLikeEmail } from "./attempt.svelte.js";
	import CheckMail from "./check-mail.svelte";
	import Field from "./field.svelte";
	import SubmitButton from "./submit-button.svelte";
	import TextLink from "./text-link.svelte";

	/**
	 * The sign-in page's card: GitHub, Google, an email address and password, or several, as `methods` says. An
	 * account whose address is not confirmed yet gets "Confirm your email first" with a new link.
	 *
	 * Each callback makes the product's call and rejects with the refusal (`postAccount` does both).
	 * After `onsubmit`, `ongithub` or `ongoogle` the product goes to the next page; the card stays busy until then.
	 */
	let {
		methods,
		title,
		lead,
		error,
		refusal,
		contact,
		githubHref,
		ongithub,
		googleHref,
		ongoogle,
		onsubmit,
		onresend,
		signUpHref,
		forgotHref,
		footer,
		class: className,
	}: {
		methods: SignInMethods;
		title?: string;
		lead?: string;
		/** Why the last sign-in failed, when the page was opened with it (Google's refusal). Gone at the next try. */
		error?: string;
		/** Or the code it was refused with (`signup_invite_only`, `account_blocked`): the card has the sentence. */
		refusal?: string;
		/** The address a blocked person can write to. */
		contact?: string;
		/** The route that sends the browser to GitHub; a full page load. */
		githubHref?: string;
		/** Or the call that starts it. */
		ongithub?: () => Promise<unknown> | void;
		/** The route that sends the browser to Google; a full page load. */
		googleHref?: string;
		/** Or the call that starts it. */
		ongoogle?: () => Promise<unknown> | void;
		onsubmit?: (values: { email: string; password: string }) => Promise<unknown>;
		/** Sends a new confirmation link. */
		onresend?: (email: string) => Promise<unknown>;
		signUpHref?: string;
		forgotHref?: string;
		/** Under everything: the terms, a language switch. */
		footer?: Snippet;
		class?: string;
	} = $props();

	const attempt = createAttempt();
	let unverified = $state(false);
	let email = $state("");
	let password = $state("");
	let shown = $state(false);
	let badEmail = $state(false);
	let noPassword = $state(false);
	let emailField = $state<HTMLInputElement | null>(null);
	let passwordField = $state<HTMLInputElement | null>(null);

	const google = $derived(methods.google && !!(googleHref || ongoogle));
	const github = $derived(!!methods.github && !!(githubHref || ongithub));
	const single = $derived([methods.email, google, github].filter(Boolean).length === 1);
	const code = $derived(attempt.tried ? attempt.code : refusal);
	const problem = $derived(attempt.tried ? attempt.error : refusal ? accountErrorText({ code: refusal }) : error);

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (attempt.busy || !onsubmit) return;
		attempt.clear();
		const address = email.trim();
		badEmail = !looksLikeEmail(address);
		noPassword = password === "";
		// Hidden again, so a password manager offers to save it.
		shown = false;
		if (!badEmail && !noPassword) {
			const outcome = await attempt.run(() => onsubmit({ email: address, password }), true);
			if (outcome.ok) return;
			if (outcome.code === "email_unverified" && onresend) {
				attempt.clear();
				password = "";
				unverified = true;
				return;
			}
			if (outcome.code !== "invalid_credentials") return;
		}
		await tick(); // So the field names its error when it gets the focus.
		(badEmail ? emailField : passwordField)?.focus();
	}

	function start(call?: () => Promise<unknown> | void) {
		if (attempt.busy || !call) return;
		void attempt.run(call, true);
	}
</script>

<svelte:window onpageshow={(event) => event.persisted && attempt.release()} />

{#snippet provider(label: string, href?: string, call?: () => Promise<unknown> | void)}
	<SubmitButton type="button" variant={single ? "default" : "outline"} busy={attempt.busy} {href} onclick={href ? undefined : () => start(call)}>{label}</SubmitButton>
{/snippet}

<AccountCard
	view={unverified ? "unverified" : "form"}
	title={unverified ? kitText("signin_unverified_title") : (title ?? kitText("signin_title"))}
	lead={unverified ? kitText("signin_unverified_lead", { email: email.trim() }) : lead}
	{footer}
	class={className}
>
	{#if unverified}
		<CheckMail onresend={() => onresend!(email.trim())} onother={() => (unverified = false)} />
	{:else}
		{#if problem}
			<!-- A sign-up rule is not the person's mistake. One line, since the notice keeps line breaks, and a <p>, since a product makes a link outside one 44 px high. -->
			<Notice tone={code?.startsWith("signup_") ? "info" : "error"}>
				<p>{problem}{#if code === "account_blocked" && contact}{" "}{kitText("signin_contact")}{" "}<a href="mailto:{contact}" class="underline underline-offset-4 wrap-anywhere">{contact}</a>{/if}</p>
			</Notice>
		{/if}
		{#if github}{@render provider(kitText("signin_github"), githubHref, ongithub)}{/if}
		{#if google}{@render provider(kitText("signin_google"), googleHref, ongoogle)}{/if}
		{#if (google || github) && methods.email}
			<div class="flex items-center gap-3 text-xs text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
				{kitText("signin_or")}
			</div>
		{/if}
		{#if methods.email}
			<!-- POST: sent before the page's script runs, the password does not end up in the address. -->
			<form method="POST" novalidate class="flex flex-col gap-4" onsubmit={submit}>
				<Field type="email" name="email" label={kitText("signin_email")} autocomplete="username" bind:value={email} bind:ref={emailField} error={badEmail ? kitText("signin_error_email") : ""} />
				<Field
					type="password"
					name="password"
					label={kitText("signin_password")}
					autocomplete="current-password"
					bind:value={password}
					bind:shown
					bind:ref={passwordField}
					error={noPassword ? kitText("signin_error_password") : ""}
				/>
				<SubmitButton busy={attempt.busy}>{kitText("signin_title")}</SubmitButton>
			</form>
			{#if forgotHref || signUpHref}
				<div class="flex flex-col items-start gap-2 text-sm text-muted-foreground max-sm:gap-0">
					{#if forgotHref}<TextLink href={forgotHref}>{kitText("signin_forgot")}</TextLink>{/if}
					{#if signUpHref}<TextLink href={signUpHref}>{kitText("signin_create")}</TextLink>{/if}
				</div>
			{/if}
		{/if}
	{/if}
</AccountCard>
