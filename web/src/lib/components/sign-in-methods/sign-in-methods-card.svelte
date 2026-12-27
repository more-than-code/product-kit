<script lang="ts">
	import { tick } from "svelte";
	import { Button } from "../button/index.js";
	import { Confirm } from "../confirm/index.js";
	import { Notice } from "../notice/index.js";
	import { SettingsRow } from "../settings/index.js";
	import { createAttempt, looksLikeEmail } from "../sign-in/attempt.svelte.js";
	import Field from "../sign-in/field.svelte";
	import RefusalNotice from "../sign-in/refusal-notice.svelte";
	import TextLink from "../sign-in/text-link.svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import { inOrder } from "../sign-in/providers.js";
	import MethodIcon from "./method-icon.svelte";
	import { EMAIL_PROVIDER, linkedProviders, providerName, type AccountMethods } from "./methods.js";

	/**
	 * The content of the page that Settings' "Sign-in methods" row opens: each outside sign-in, then
	 * the password and the second address, with Add and Remove. It asks for the password when the session is no longer fresh, or
	 * for a new sign-in on an account without one; the server decides (`server/account`'s `ProveOwner`).
	 *
	 * Each callback makes the product's call and rejects with the refusal (`postAccount` does both).
	 */
	let {
		methods,
		providers,
		email,
		passwordHref,
		helpHref,
		refusal,
		onadd,
		onaddemail,
		onremove,
		onsigninagain,
		class: className,
	}: {
		/** What the server's `Methods` answered. */
		methods: AccountMethods;
		/** The outside sign-ins the product offers: `["github", "google"]`. Their order here changes nothing: the kit has one for every product. */
		providers: readonly string[];
		/** The account's address, which goes with the password. */
		email?: string;
		/** The page where the password is changed, or set for the first time. */
		passwordHref?: string;
		/** The product's page with `SignInMethodsHelp`: a link to it stands under the list. */
		helpHref?: string;
		/** The code the provider's callback was refused with, when the page was opened with it. Gone at the next try. */
		refusal?: string;
		/** Starts the provider's sign-in, and takes the browser there; the card stays busy until then. `password` is "" when none was asked. */
		onadd: (provider: string, password: string) => Promise<unknown>;
		/**
		 * Asks for a link to an address, to sign in with it and a password (`AddEmailSignIn`); resolves the same for every
		 * address. With it, an account without a password gets Add beside "Email and password".
		 */
		onaddemail?: (email: string) => Promise<unknown>;
		/** Removes it; `provider` is "email" for the second address. The product then reads `methods` again. */
		onremove: (provider: string, password: string) => Promise<unknown>;
		/** Signs the person out and takes them to the sign-in page, and back here after it. */
		onsigninagain: () => Promise<unknown> | void;
		class?: string;
	} = $props();

	const uid = $props.id();
	const attempt = createAttempt();
	let root = $state<HTMLElement | null>(null);
	let open = $state(false);
	let asked = $state.raw({ provider: "", name: "", remove: false });
	/** The server found the session too old, though it was fresh when the page read it. */
	let stale = $state(false);
	let password = $state("");
	let shown = $state(false);
	let missing = $state(false);
	let field = $state<HTMLInputElement | null>(null);
	let removed = $state("");
	let address = $state("");
	let badAddress = $state(false);
	/** Where the last link went. */
	let sent = $state("");

	const linked = $derived(linkedProviders(methods));
	const rows = $derived(inOrder([...providers, ...linked]));
	/** The only way in: no Remove, and why. */
	const only = $derived(!methods.password && linked.length === 1);
	const proof = $derived(methods.fresh && !stale ? "none" : methods.password ? "password" : "sign-in");
	/** As it was at the press: the address is gone from `methods` while the dialog closes. */
	const name = $derived(asked.name);
	const addsEmail = $derived(asked.provider === EMAIL_PROVIDER && !asked.remove);
	const wrong = $derived(attempt.code === "wrong_password");
	const asks = $derived.by(() => {
		if (proof === "sign-in") return { title: kitText("methods_again_title"), message: kitText("methods_again_lead"), confirm: kitText("signin_title") };
		if (asked.remove) return { title: kitText("methods_remove_title", { method: name }), message: asked.provider === EMAIL_PROVIDER ? kitText("methods_email_remove_lead", { email: name }) : kitText("methods_remove_lead", { method: name }), confirm: kitText("methods_remove") };
		if (addsEmail) return { title: kitText("methods_email_add"), message: kitText("methods_email_lead"), confirm: kitText("signin_send_link") };
		return { title: kitText("methods_add_name", { method: name }), message: kitText("methods_add_lead", { method: name }), confirm: kitText("methods_continue") };
	});

	/** The second address has a row of its own, below the one that adds it. */
	const buttonId = (provider: string, remove: boolean) => `${uid}-${provider}${remove && provider === EMAIL_PROVIDER ? "-second" : ""}`;

	const labels = (provider: string) =>
		methods.identities
			.filter((identity) => identity.provider === provider && identity.label)
			.map((identity) => identity.label)
			.join(kitText("methods_comma"));

	function press(provider: string, remove: boolean) {
		if (attempt.busy) return;
		asked = { provider, name: provider === EMAIL_PROVIDER ? (methods.added_email ?? "") : providerName(provider), remove };
		attempt.clear();
		removed = "";
		sent = "";
		password = "";
		shown = false;
		missing = false;
		address = email ?? "";
		badAddress = false;
		if (remove || provider === EMAIL_PROVIDER || proof !== "none") open = true;
		else void go();
	}

	async function go() {
		if (attempt.busy) return;
		const { provider, remove } = asked;
		const before = proof;
		if (before === "sign-in") return void (await attempt.run(onsigninagain, true));
		if (addsEmail) return void (await addEmail());
		missing = before === "password" && !password;
		if (!missing) {
			shown = false;
			const outcome = await attempt.run(() => (remove ? onremove : onadd)(provider, password), !remove);
			if (outcome.ok) return done(name, remove);
			if (outcome.code === "proof_needed" && before === "none") {
				attempt.clear();
				stale = true;
				open = true;
			}
		}
		await tick(); // So the field is there, and names its error when it gets the focus.
		field?.focus();
	}

	async function addEmail() {
		const to = address.trim();
		badAddress = !looksLikeEmail(to);
		if (!badAddress) {
			const outcome = await attempt.run(() => onaddemail?.(to));
			if (outcome.ok) {
				sent = to;
				open = false;
				return;
			}
			badAddress = outcome.code === "invalid";
			if (badAddress || outcome.code === "proof_needed") attempt.clear();
			if (outcome.code === "proof_needed") stale = true;
		}
		await tick(); // So the field names its error when it gets the focus.
		field?.focus();
	}

	function done(method: string, remove: boolean) {
		// Adding goes on at the provider: the page is on its way out.
		if (!remove) return;
		removed = kitText("methods_removed", { method });
		password = "";
		open = false;
	}

	function cancel() {
		attempt.clear();
		password = "";
	}

	/** To the row's button, or to the list when the button went with the method. */
	function refocus(event: Event) {
		event.preventDefault();
		(document.getElementById(buttonId(asked.provider, asked.remove)) ?? root)?.focus();
	}
</script>

{#snippet action(provider: string, on: boolean, label: string)}
	<Button
		id={buttonId(provider, on)}
		variant="outline"
		size="sm"
		class="aria-disabled:opacity-50"
		aria-label={label}
		aria-disabled={attempt.busy || undefined}
		aria-busy={(attempt.busy && asked.provider === provider && asked.remove === on) || undefined}
		onclick={() => press(provider, on)}
	>
		{kitText(on ? "methods_remove" : "methods_add")}
	</Button>
{/snippet}

<svelte:window onpageshow={(event) => event.persisted && attempt.release()} />

<div bind:this={root} tabindex="-1" data-slot="sign-in-methods" class={cn("flex min-w-0 flex-col gap-3 outline-none", className)}>
	{#if !open}<RefusalNotice {attempt} {refusal} />{/if}
	{#if sent}<Notice text={kitText("methods_email_sent", { email: sent })} />{/if}
	<div class="border-border bg-card text-card-foreground divide-border divide-y overflow-hidden rounded-lg border">
		{#each rows as provider (provider)}
			{@const on = linked.includes(provider)}
			<SettingsRow title={providerName(provider)} description={on ? labels(provider) : kitText("methods_not_added")} data-provider={provider}>
				{#snippet leading()}<MethodIcon method={provider} />{/snippet}
				{#snippet trailing()}
					{#if !on || !only}
						{@render action(provider, on, kitText(on ? "methods_remove_name" : "methods_add_name", { method: providerName(provider) }))}
					{/if}
				{/snippet}
			</SettingsRow>
		{/each}
		{#if methods.password || passwordHref || onaddemail}
			<SettingsRow
				title={kitText(onaddemail ? "methods_email" : "signin_password")}
				description={methods.password ? email : kitText(onaddemail ? "methods_not_added" : "methods_not_set")}
			>
				{#snippet leading()}<MethodIcon method="password" />{/snippet}
				{#snippet trailing()}
					{#if onaddemail && !methods.password}
						{@render action(EMAIL_PROVIDER, false, kitText("methods_email_add"))}
					{:else if passwordHref}
						<Button variant="outline" size="sm" href={passwordHref} aria-label={kitText(methods.password ? "methods_password_change" : "methods_password_set")}>
							{kitText(methods.password ? "methods_change" : "methods_set")}
						</Button>
					{/if}
				{/snippet}
			</SettingsRow>
		{/if}
		{#if methods.added_email}
			<SettingsRow title={kitText("methods_email_second")} description={methods.added_email} data-provider={EMAIL_PROVIDER}>
				{#snippet leading()}<MethodIcon method={EMAIL_PROVIDER} />{/snippet}
				{#snippet trailing()}{@render action(EMAIL_PROVIDER, true, kitText("methods_remove_name", { method: methods.added_email ?? "" }))}{/snippet}
			</SettingsRow>
		{/if}
	</div>
	{#if only}<p class="text-muted-foreground px-1 text-xs">{kitText("methods_only")}</p>{/if}
	{#if helpHref}<div class="text-muted-foreground px-1 text-sm"><TextLink href={helpHref}>{kitText("methods_help_link")}</TextLink></div>{/if}
	<p role="status" class="sr-only">{removed}</p>
</div>

<Confirm bind:open title={asks.title} message={asks.message} confirmLabel={asks.confirm} destructive={asked.remove && proof !== "sign-in"} busy={attempt.busy} holdOutside={password !== "" || (addsEmail && address !== (email ?? ""))} onconfirm={go} oncancel={cancel} onCloseAutoFocus={refocus}>
	{#snippet details()}
		{#if attempt.error && !wrong}<Notice tone="error" text={attempt.error} />{/if}
		{#if addsEmail && proof !== "sign-in"}
			<form
				method="POST"
				novalidate
				onsubmit={(event) => {
					event.preventDefault();
					void go();
				}}
			>
				<Field
					type="email"
					name="email"
					label={kitText("signin_email")}
					autocomplete="email"
					bind:value={address}
					bind:ref={field}
					error={badAddress ? kitText("signin_error_email") : ""}
				/>
			</form>
		{:else if proof === "password"}
			<!-- POST: sent before the page's script runs, the password does not end up in the address. -->
			<form
				method="POST"
				novalidate
				onsubmit={(event) => {
					event.preventDefault();
					void go();
				}}
			>
				<Field
					type="password"
					name="password"
					label={kitText("deletion_confirm_password")}
					autocomplete="current-password"
					bind:value={password}
					bind:shown
					bind:ref={field}
					error={missing ? kitText("signin_error_password") : wrong ? attempt.error : ""}
				/>
			</form>
		{/if}
	{/snippet}
</Confirm>
