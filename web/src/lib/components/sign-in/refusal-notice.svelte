<script lang="ts">
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { accountErrorText } from "./answer.js";
	import type { createAttempt } from "./attempt.svelte.js";

	/** Why the last try was refused: this page's own, else the one the page was opened with. */
	let {
		attempt,
		error,
		refusal,
		contact,
	}: { attempt: ReturnType<typeof createAttempt>; error?: string; refusal?: string; contact?: string } = $props();

	const code = $derived(attempt.tried ? attempt.code : refusal);
	const problem = $derived(attempt.tried ? attempt.error : refusal ? accountErrorText({ code: refusal }) : error);
</script>

{#if problem}
	<!-- A sign-up rule is not the person's mistake. One line, since the notice keeps line breaks, and a <p>, since a product makes a link outside one 44 px high. -->
	<Notice tone={code?.startsWith("signup_") ? "info" : "error"}>
		<p>{problem}{#if code === "account_blocked" && contact}{" "}{kitText("signin_contact")}{" "}<a href="mailto:{contact}" class="underline underline-offset-4 wrap-anywhere">{contact}</a>{/if}</p>
	</Notice>
{/if}
