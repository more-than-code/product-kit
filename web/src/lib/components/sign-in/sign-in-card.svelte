<script lang="ts">
	import { tick, type Snippet } from "svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import AccountCard from "./account-card.svelte";
	import { createAttempt, looksLikeEmail } from "./attempt.svelte.js";
	import CheckMail from "./check-mail.svelte";
	import Field from "./field.svelte";
	import { createHumanGate, type HumanCheckOptions } from "./human-gate.svelte.js";
	import MethodsHint from "./methods-hint.svelte";
	import ProviderButtons from "./provider-buttons.svelte";
	import type { AppleSignIn, SignInFirst, SignInMethods } from "./providers.js";
	import RefusalNotice from "./refusal-notice.svelte";
	import SubmitButton from "./submit-button.svelte";
	import TextLink from "./text-link.svelte";

	/**
	 * The sign-in page's card: Google, Apple, GitHub, an email address and password, or several, as `methods` says, always in that order. An
	 * account whose address is not confirmed yet gets "Confirm your email first" with a new link.
	 *
	 * Each callback makes the product's call and rejects with the refusal (`postAccount` does both).
	 * After `onsubmit`, `ongithub`, `ongoogle` or `apple.onstart` the product goes to the next page; the card stays busy until then.
	 */
	let {
		methods,
		title,
		lead,
		error,
		refusal,
		contact,
		signInFirst,
		methodsHint = false,
		methodsHelpHref,
		githubHref,
		ongithub,
		googleHref,
		ongoogle,
		apple,
		humanCheck,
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
		/** With `sign_in_first`: which way in was refused, and whether the product opens the Sign-in methods page after this sign-in. */
		signInFirst?: SignInFirst;
		/**
		 * The product has a Sign-in methods page, so the card tells everybody, before they start, to sign in to the account they
		 * have and add other ways there. Without that page leave it out: it is untrue.
		 */
		methodsHint?: boolean;
		/** The product's page with `SignInMethodsHelp`: the note links to it. */
		methodsHelpHref?: string;
		/** The route that sends the browser to GitHub; a full page load. */
		githubHref?: string;
		/** Or the call that starts it. */
		ongithub?: () => Promise<unknown> | void;
		/** The route that sends the browser to Google; a full page load. */
		googleHref?: string;
		/** Or the call that starts it. */
		ongoogle?: () => Promise<unknown> | void;
		/** Apple's button, with the logo files the product has from Apple. */
		apple?: AppleSignIn;
		/** The check that a person is there, for when the server asks for one before it sends the confirmation link again. Signing in never needs it. Without it none shows. */
		humanCheck?: HumanCheckOptions;
		onsubmit?: (values: { email: string; password: string }) => Promise<unknown>;
		/** Sends a new confirmation link. The token comes with a passed check, for `account.WithHumanToken`. */
		onresend?: (email: string, humanToken?: string) => Promise<unknown>;
		signUpHref?: string;
		forgotHref?: string;
		/** Under everything: the terms, a language switch. */
		footer?: Snippet;
		class?: string;
	} = $props();

	const attempt = createAttempt();
	const gate = createHumanGate(() => humanCheck, "sign-up");
	let unverified = $state(false);
	let email = $state("");
	let password = $state("");
	let shown = $state(false);
	let badEmail = $state(false);
	let noPassword = $state(false);
	let emailField = $state<HTMLInputElement | null>(null);
	let passwordField = $state<HTMLInputElement | null>(null);

	const links = $derived({ methods, githubHref, ongithub, googleHref, ongoogle, apple });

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
</script>

<svelte:window onpageshow={(event) => event.persisted && attempt.release()} />

<AccountCard
	view={unverified ? "unverified" : "form"}
	title={unverified ? kitText("signin_unverified_title") : (title ?? kitText("signin_title"))}
	lead={unverified ? kitText("signin_unverified_lead", { email: email.trim() }) : lead}
	{footer}
	class={className}
>
	{#if unverified}
		<CheckMail {gate} onresend={(token) => (token ? onresend!(email.trim(), token) : onresend!(email.trim()))} onother={() => (unverified = false)} />
	{:else}
		<!-- The notice for an address that has an account says the same, and more. -->
		{#if methodsHint && (attempt.tried ? attempt.code : refusal) !== "sign_in_first"}<MethodsHint helpHref={methodsHelpHref} />{/if}
		<RefusalNotice {attempt} {error} {refusal} {contact} {signInFirst} />
		<ProviderButtons {links} {attempt} />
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
