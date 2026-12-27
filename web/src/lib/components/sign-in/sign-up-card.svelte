<script lang="ts">
	import { tick, untrack, type Snippet } from "svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import AccountCard from "./account-card.svelte";
	import AgreementBox from "./agreement-box.svelte";
	import { createAttempt } from "./attempt.svelte.js";
	import CheckMail from "./check-mail.svelte";
	import EmailForm from "./email-form.svelte";
	import Field from "./field.svelte";
	import { createHumanGate, type HumanCheckOptions } from "./human-gate.svelte.js";
	import MethodsHint from "./methods-hint.svelte";
	import ProviderButtons from "./provider-buttons.svelte";
	import { offered, type AppleSignIn, type SignInMethods } from "./providers.js";
	import RefusalNotice from "./refusal-notice.svelte";
	import TextLink from "./text-link.svelte";

	/**
	 * The sign-up page's card: a name and an email address, then "Check your email". It asks for no
	 * password: the person chooses it on the page the mailed link opens (`SetPasswordCard`). The
	 * text after sending is the same for a new and a taken address (`tellsOwner` picks which).
	 *
	 * With `methods` it also has `SignInCard`'s Google, Apple and GitHub buttons. With `agreement` it has a box to
	 * tick, and until then nothing here makes an account: neither the form nor a button calls the product.
	 */
	let {
		methods = { email: true, google: false },
		title,
		lead,
		agreement,
		agreementError,
		agreementMissing = false,
		error,
		refusal,
		contact,
		tellsOwner = false,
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
		signInHref,
		forgotHref,
		footer,
		class: className,
	}: {
		/** What the server has on. Left out: email only. */
		methods?: SignInMethods;
		title?: string;
		lead?: string;
		/** What the person must agree to before an account is made ("I'm 16 or older and agree to the Terms"): the words beside a box. */
		agreement?: Snippet;
		/** What the box says when it was not ticked, in place of "Tick this box first." */
		agreementError?: string;
		/** The page was opened because the server turned back an account without it: the box says so at once. */
		agreementMissing?: boolean;
		/** Why the last try failed, when the page was opened with it (Google's refusal). Gone at the next try. */
		error?: string;
		/** Or the code it was refused with (`signup_full`): the card has the sentence. */
		refusal?: string;
		/** The address a blocked person can write to. */
		contact?: string;
		/**
		 * The server mails the owner of a taken address how they sign in (`server/account`'s `TellOwner`), so the
		 * text after sending promises an email to every address. Leave it out until it does: it is untrue before.
		 */
		tellsOwner?: boolean;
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
		/** The check that a person is there, for when the server asks for one on a busy day. Without it none shows. */
		humanCheck?: HumanCheckOptions;
		/** Registers the address; rejects with the refusal. An empty name is the server's to fill in. The token comes with a passed check, for `account.WithHumanToken`. */
		onsubmit: (values: { name: string; email: string; humanToken?: string }) => Promise<unknown>;
		onresend: (email: string, humanToken?: string) => Promise<unknown>;
		signInHref: string;
		forgotHref?: string;
		footer?: Snippet;
		class?: string;
	} = $props();

	const uid = $props.id();
	const labelId = `${uid}-agreement`;
	const attempt = createAttempt();
	const gate = createHumanGate(() => humanCheck, "sign-up");
	let name = $state("");
	let email = $state("");
	let sent = $state(false);
	let agreed = $state(false);
	let missing = $state(untrack(() => agreementMissing));
	let box = $state<HTMLElement | null>(null);

	const links = $derived({ methods, githubHref, ongithub, googleHref, ongoogle, apple });
	const others = $derived(Object.values(offered(links)).includes(true));
	const sentText = $derived(tellsOwner ? kitText("signin_signup_sent_owner", { email }) : kitText("signin_signup_sent", { email }));
	/** The notice for an address that has an account says the same as the note. */
	const hinted = $derived(methodsHint && (attempt.tried ? attempt.code : refusal) !== "sign_in_first");
	const held = $derived(!!agreement && !agreed);

	async function onheld() {
		missing = true;
		await tick(); // So the box names its error when it gets the focus.
		box?.focus();
	}
</script>

<svelte:window onpageshow={(event) => event.persisted && attempt.release()} />

<AccountCard
	view={sent ? "sent" : "form"}
	title={sent ? kitText("signin_mail_title") : (title ?? kitText("signin_create"))}
	lead={sent ? sentText : (lead ?? (others ? undefined : kitText("signin_signup_lead")))}
	{footer}
	class={className}
>
	{#if sent}
		<CheckMail {gate} onresend={(token) => (token ? onresend(email, token) : onresend(email))} onother={() => (sent = false)} {signInHref} {forgotHref} />
	{:else}
		{#if hinted}<MethodsHint {signInHref} helpHref={methodsHelpHref} />{/if}
		<RefusalNotice {attempt} {error} {refusal} {contact} />
		<!-- Above every way in, since it holds them all. -->
		{#if agreement}<AgreementBox {labelId} error={agreementError} bind:checked={agreed} bind:missing bind:ref={box}>{@render agreement()}</AgreementBox>{/if}
		<ProviderButtons {links} {attempt} {held} heldBy={labelId} {onheld} {gate} />
		{#if methods.email}
			<!-- The mailed link is the form's; beside a button that needs none it stands with the form. -->
			{#if others && !lead}<p class="text-sm text-muted-foreground">{kitText("signin_signup_lead")}</p>{/if}
			<EmailForm
				{email}
				{attempt}
				{held}
				heldBy={labelId}
				{onheld}
				{gate}
				submitLabel={kitText("signin_signup_submit")}
				onsubmit={(address, humanToken) => onsubmit({ name: name.trim(), email: address, ...(humanToken && { humanToken }) })}
				onsent={(address) => {
					email = address;
					sent = true;
				}}
			>
				<!-- 200 is `server/account`'s bound; it cuts a longer name. -->
				<Field type="text" name="name" label={kitText("signin_name")} autocomplete="name" maxlength={200} bind:value={name} />
			</EmailForm>
		{/if}
		{#if !hinted}<div class="text-sm text-muted-foreground"><TextLink href={signInHref}>{kitText("signin_have_account")}</TextLink></div>{/if}
	{/if}
</AccountCard>
