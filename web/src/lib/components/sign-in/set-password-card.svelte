<script lang="ts">
	import { onMount, tick, type Snippet } from "svelte";
	import { Button } from "../button/index.js";
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import AccountCard from "./account-card.svelte";
	import { AccountRefusal, accountErrorText, PASSWORD_MAX, PASSWORD_MIN } from "./answer.js";
	import { createAttempt } from "./attempt.svelte.js";
	import CheckMail from "./check-mail.svelte";
	import EmailForm from "./email-form.svelte";
	import Field from "./field.svelte";
	import { createHumanGate, type HumanCheckOptions } from "./human-gate.svelte.js";
	import { takeLinkToken } from "./link-token.js";
	import SubmitButton from "./submit-button.svelte";
	import TextLink from "./text-link.svelte";

	/**
	 * The card of the page a mailed link opens: the sign-up's (`purpose="verify"`), a password reset's,
	 * or the one that adds an address and a password to the account that is signed in (`"add"`). It takes the token out of the address (`/verify#<token>`), shows whose link it is and
	 * takes the new password. Only the button uses the link up, so a mail scanner that opens it does
	 * no harm. A dead link offers a new one; no connection or a limit offers "Try again" with the same.
	 */
	let {
		purpose,
		title,
		oninspect,
		onsubmit,
		humanCheck,
		onresend,
		forgotHref,
		methodsHref,
		signInHref,
		footer,
		class: className,
	}: {
		title?: string;
		/** Whose link it is, without using it up; rejects with the refusal. */
		oninspect: (token: string) => Promise<{ email: string }>;
		/**
		 * Sets the password; rejects with the refusal. After "verify" and "add" the product goes to the next page and
		 * the card stays busy until then; after "reset" the card says it is done and links to sign in.
		 */
		onsubmit: (values: { token: string; password: string }) => Promise<unknown>;
		signInHref: string;
		footer?: Snippet;
		class?: string;
	} & (
		| {
				purpose: "verify";
				/** The check that a person is there, for when the server asks for one before it sends a new link. Without it none shows. */
				humanCheck?: HumanCheckOptions;
				/** Sends a new confirmation link to an address. The token comes with a passed check, for `account.WithHumanToken`. */
				onresend: (email: string, humanToken?: string) => Promise<unknown>;
				forgotHref?: undefined;
				methodsHref?: undefined;
		  }
		| {
				purpose: "reset";
				/** Where a new reset link is asked for. */
				forgotHref: string;
				onresend?: undefined;
				humanCheck?: undefined;
				methodsHref?: undefined;
		  }
		| {
				purpose: "add";
				/** The page with `SignInMethodsCard`, where a new link is asked for. */
				methodsHref: string;
				onresend?: undefined;
				humanCheck?: undefined;
				forgotHref?: undefined;
		  }
	) = $props();

	const attempt = createAttempt();
	const gate = createHumanGate(() => humanCheck, "sign-up");
	let view = $state<"checking" | "ready" | "retry" | "dead" | "sent" | "done" | "signed-out">("checking");
	/** Why the link cannot be used, when it is not simply dead. */
	let ended = $state("");
	let token = "";
	let email = $state("");
	let password = $state("");
	let shown = $state(false);
	let weak = $state(false);
	let passwordField = $state<HTMLInputElement | null>(null);

	/** With "add", a refusal no other try with this link gets past. The dead view says it. */
	function ends(code: string | undefined): boolean {
		ended = purpose === "add" && (code === "has_password" || code === "email_taken") ? code : "";
		return code === "invalid_token" || ended !== "";
	}

	async function inspect() {
		const checked = token;
		view = "checking";
		let signedOut = false;
		const outcome = await attempt.run(() =>
			oninspect(checked).catch((error: unknown) => {
				signedOut = purpose === "add" && error instanceof AccountRefusal && error.status === 401;
				throw error;
			})
		);
		// Another link was opened in this tab meanwhile.
		if (checked !== token) return;
		if (outcome.ok) {
			email = outcome.value.email;
			view = "ready";
		} else if (ends(outcome.code)) view = "dead";
		else view = signedOut ? "signed-out" : "retry";
	}

	function open(found: string) {
		token = found;
		email = "";
		password = "";
		shown = false;
		weak = false;
		void inspect();
	}

	onMount(() => {
		const found = takeLinkToken();
		if (found) open(found);
		else view = "dead";
	});

	/** A second link opened in the same tab changes only the fragment, which loads no page. */
	function hashchange() {
		const found = takeLinkToken();
		if (found) open(found);
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (attempt.busy) return;
		attempt.clear();
		// Hidden again, so a password manager offers to save it.
		shown = false;
		weak = password.length < PASSWORD_MIN || password.length > PASSWORD_MAX;
		if (!weak) {
			const used = token;
			const outcome = await attempt.run(() => onsubmit({ token: used, password }), purpose !== "reset");
			if (used !== token) return;
			if (outcome.ok) {
				if (purpose === "reset") {
					password = "";
					view = "done";
				}
				return;
			}
			if (ends(outcome.code)) {
				attempt.clear();
				password = "";
				view = "dead";
				return;
			}
			if (outcome.code !== "weak_password") return;
			attempt.clear();
			weak = true;
		}
		await tick(); // So the field names its error when it gets the focus.
		passwordField?.focus();
	}

	const submitLabels = { verify: "signin_verify_submit", reset: "signin_reset_submit", add: "signin_add_submit" } as const;
	const heading = $derived.by(() => {
		if (view === "dead") return kitText("signin_link_dead_title");
		if (view === "sent") return kitText("signin_mail_title");
		if (view === "done") return kitText("signin_reset_done_title");
		if (view === "signed-out") return kitText("signin_add_signed_out_title");
		return title ?? kitText(purpose === "reset" ? "signin_reset_title" : "signin_verify_title");
	});
	const lead = $derived.by(() => {
		if (view === "checking") return kitText("signin_link_checking");
		if (view === "ready") return kitText("signin_password_for", { email });
		if (view === "signed-out") return kitText("signin_add_signed_out_lead");
		if (view === "dead" && ended) return ended === "email_taken" ? kitText("signin_error_added_taken") : accountErrorText({ code: ended });
		if (view === "dead") return kitText(purpose === "verify" ? "signin_link_dead_verify" : "signin_link_dead_reset");
		if (view === "sent") return kitText("signin_verify_sent", { email });
		if (view === "done") return kitText("signin_reset_done_lead");
		return undefined;
	});
</script>

<svelte:window onhashchange={hashchange} onpageshow={(event) => event.persisted && attempt.release()} />

<AccountCard {view} title={heading} {lead} {footer} class={className}>
	{#if view === "ready"}
		<!-- POST: sent before the page's script runs, the password does not end up in the address. -->
		<form method="POST" novalidate class="flex flex-col gap-4" onsubmit={submit}>
			{#if attempt.error}<Notice tone="error" text={attempt.error} />{/if}
			<!-- Lets a password manager save the password with the address. -->
			<input type="email" name="email" autocomplete="username" value={email} readonly tabindex="-1" aria-hidden="true" class="sr-only" />
			<Field
				type="password"
				name="password"
				label={kitText(purpose === "reset" ? "signin_new_password" : "signin_password")}
				autocomplete="new-password"
				bind:value={password}
				bind:shown
				bind:ref={passwordField}
				hint={kitText("signin_password_hint", { min: PASSWORD_MIN })}
				error={weak ? accountErrorText({ code: "weak_password" }) : ""}
			/>
			<SubmitButton busy={attempt.busy}>{kitText(submitLabels[purpose])}</SubmitButton>
		</form>
	{:else if view === "retry"}
		<Notice tone="error" text={attempt.error} />
		<Button size="lg" class="w-full" onclick={inspect}>{kitText("try_again")}</Button>
	{:else if view === "dead"}
		{#if onresend}
			<EmailForm
				{email}
				{gate}
				submitLabel={kitText("signin_send_link")}
				onsubmit={onresend}
				onsent={(address) => {
					email = address;
					view = "sent";
				}}
			/>
		{:else}
			<Button size="lg" class="w-full" href={forgotHref ?? methodsHref}>{kitText(ended ? "signin_add_back" : "signin_get_link")}</Button>
		{/if}
		{#if purpose !== "add"}<div class="text-sm text-muted-foreground"><TextLink href={signInHref}>{kitText("signin_back")}</TextLink></div>{/if}
	{:else if view === "sent" && onresend}
		<CheckMail {gate} onresend={(token) => (token ? onresend(email, token) : onresend(email))} onother={() => (view = "dead")} {signInHref} />
	{:else if view === "done" || view === "signed-out"}
		<Button size="lg" class="w-full" href={signInHref}>{kitText("signin_title")}</Button>
	{/if}
</AccountCard>
