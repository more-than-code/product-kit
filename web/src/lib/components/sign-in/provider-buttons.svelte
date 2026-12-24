<script lang="ts">
	import { kitText } from "../i18n/kit-text.svelte.js";
	import type { createAttempt } from "./attempt.svelte.js";
	import GoogleLogo from "./google-logo.svelte";
	import { offered, type ProviderLinks } from "./providers.js";
	import SubmitButton from "./submit-button.svelte";

	/** GitHub's and Google's buttons, and the "or" between them and the email form. */
	let {
		links,
		attempt,
		held = false,
		heldBy,
		onheld,
	}: {
		links: ProviderLinks;
		attempt: ReturnType<typeof createAttempt>;
		/** Something above must be done first: the buttons look off, and a press calls `onheld`. */
		held?: boolean;
		/** The id of the text that says what. */
		heldBy?: string;
		onheld?: () => void;
	} = $props();

	const show = $derived(offered(links));

	function start(call?: () => Promise<unknown> | void) {
		if (attempt.busy) return;
		if (held) onheld?.();
		else if (call) void attempt.run(call, true);
	}
</script>

{#if show.github}
	{@const href = held ? undefined : links.githubHref}
	<SubmitButton type="button" variant={show.google || links.methods.email ? "outline" : "default"} busy={attempt.busy} {held} {heldBy} {href} onclick={href ? undefined : () => start(links.ongithub)}>
		{kitText("signin_github")}
	</SubmitButton>
{/if}
{#if show.google}
	{@const href = held ? undefined : links.googleHref}
	<!-- Never filled with the product's own colour: Google allows its logo on a neutral button only. -->
	<SubmitButton type="button" variant="outline" busy={attempt.busy} {held} {heldBy} {href} onclick={href ? undefined : () => start(links.ongoogle)}>
		<GoogleLogo />{kitText("signin_google")}
	</SubmitButton>
{/if}
{#if (show.google || show.github) && links.methods.email}
	<div class="flex items-center gap-3 text-xs text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
		{kitText("signin_or")}
	</div>
{/if}
