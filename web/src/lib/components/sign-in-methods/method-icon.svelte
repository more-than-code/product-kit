<script lang="ts">
	import KeyRound from "@lucide/svelte/icons/key-round";
	import Mail from "@lucide/svelte/icons/mail";
	import LogIn from "@lucide/svelte/icons/log-in";
	import GitHubLogo from "../sign-in/github-logo.svelte";
	import { GOOGLE_LOGO } from "../sign-in/google-logo.js";

	/**
	 * What stands before a method's name. Apple gets the plain sign-in icon: its logo may only be used inside a
	 * Sign in with Apple button (https://developer.apple.com/design/human-interface-guidelines/sign-in-with-apple).
	 */
	let { method }: { method: string } = $props();
</script>

{#if method === "google"}
	<img src={GOOGLE_LOGO} alt="" width="20" height="20" class="size-5 shrink-0" />
{:else if method === "github"}
	<GitHubLogo class="text-black dark:text-white" />
{:else if method === "password"}
	<KeyRound class="text-muted-foreground size-5 shrink-0" aria-hidden="true" />
{:else if method === "email"}
	<Mail class="text-muted-foreground size-5 shrink-0" aria-hidden="true" />
{:else}
	<LogIn class="text-muted-foreground size-5 shrink-0" aria-hidden="true" />
{/if}
