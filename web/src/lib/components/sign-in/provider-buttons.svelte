<script lang="ts">
	import { kitText } from "../i18n/kit-text.svelte.js";
	import type { createAttempt } from "./attempt.svelte.js";
	import AppleButton from "./apple-button.svelte";
	import GitHubLogo from "./github-logo.svelte";
	import GoogleButton from "./google-button.svelte";
	import { offered, type ProviderLinks } from "./providers.js";
	import SubmitButton from "./submit-button.svelte";

	/** Google's, Apple's and GitHub's buttons, in the kit's one order (`providers.ts`), and the "or" between them and the email form. */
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

{#if show.google}
	{@const href = held ? undefined : links.googleHref}
	<GoogleButton busy={attempt.busy} {held} {heldBy} {href} onclick={href ? undefined : () => start(links.ongoogle)} />
{/if}
{#if show.apple && links.apple}
	{@const href = held ? undefined : links.apple.href}
	<AppleButton logo={links.apple.logo} busy={attempt.busy} {held} {heldBy} {href} onclick={href ? undefined : () => start(links.apple?.onstart)} />
{/if}
{#if show.github}
	{@const href = held ? undefined : links.githubHref}
	{@const outline = show.google || show.apple || links.methods.email}
	<SubmitButton type="button" variant={outline ? "outline" : "default"} class="gap-2.5" busy={attempt.busy} {held} {heldBy} {href} onclick={href ? undefined : () => start(links.ongithub)}>
		<GitHubLogo class={outline ? "text-black dark:text-white" : undefined} />{kitText("signin_github")}
	</SubmitButton>
{/if}
{#if (show.google || show.github || show.apple) && links.methods.email}
	<div class="flex items-center gap-3 text-xs text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
		{kitText("signin_or")}
	</div>
{/if}
