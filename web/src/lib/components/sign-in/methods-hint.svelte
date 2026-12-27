<script lang="ts">
	import { kitText } from "../i18n/kit-text.svelte.js";
	import TextLink from "./text-link.svelte";

	/** For everybody, before they start: use the account you have and add other ways there. With the product's help page and, on sign-up, the way to sign in. */
	let { helpHref, signInHref }: { helpHref?: string; signInHref?: string } = $props();
</script>

<div data-slot="methods-hint" class="flex flex-col items-start gap-2 text-sm text-muted-foreground max-sm:gap-0">
	<p>{kitText("signin_have_account_hint")}</p>
	{#if signInHref}<TextLink href={signInHref}>{kitText("signin_have_account")}</TextLink>{/if}
	{#if helpHref}<TextLink href={helpHref}>{kitText("signin_methods_more")}</TextLink>{/if}
</div>
