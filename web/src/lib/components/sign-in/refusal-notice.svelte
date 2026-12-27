<script lang="ts">
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { accountErrorText } from "./answer.js";
	import type { createAttempt } from "./attempt.svelte.js";
	import { knownProvider, type SignInFirst } from "./providers.js";

	/** Why the last try was refused: this page's own, else the one the page was opened with. */
	let {
		attempt,
		error,
		refusal,
		contact,
		signInFirst,
	}: { attempt: ReturnType<typeof createAttempt>; error?: string; refusal?: string; contact?: string; signInFirst?: SignInFirst } = $props();

	const code = $derived(attempt.tried ? attempt.code : refusal);
	/** The name of the way in that was refused; "" for one the kit does not know, since it may come from the address bar. */
	const method = $derived(code === "sign_in_first" ? knownProvider(signInFirst?.provider) : "");
	const problem = $derived.by(() => {
		if (method) return kitText(signInFirst?.opensMethods ? "signin_first_opens" : "signin_first_with", { method });
		return attempt.tried ? attempt.error : refusal ? accountErrorText({ code: refusal }) : error;
	});
	/** A sign-up rule and an address that has an account are no mistake: they say what comes next. */
	const calm = $derived(code?.startsWith("signup_") || code === "sign_in_first");
</script>

{#if problem}
	<!-- One line, since the notice keeps line breaks, and a <p>, since a product makes a link outside one 44 px high. -->
	<Notice tone={calm ? "info" : "error"}>
		<p>{problem}{#if code === "account_blocked" && contact}{" "}{kitText("signin_contact")}{" "}<a href="mailto:{contact}" class="underline underline-offset-4 wrap-anywhere">{contact}</a>{/if}</p>
	</Notice>
{/if}
