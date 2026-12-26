<script lang="ts">
	import { onMount } from "svelte";
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import { loadTurnstile, turnstileLanguage } from "./turnstile.js";

	/**
	 * Cloudflare Turnstile's box, which finds out whether a person is there; the server asks Cloudflare
	 * about its token (`server/humancheck`). Its script loads when this shows, so show it only when the
	 * check is needed. A token works once: for the next one, show the component anew (`{#key}`).
	 *
	 * `SignUpCard` and the other sign-in cards show it themselves.
	 */
	let {
		siteKey,
		action,
		onpass,
		onfail,
		class: className,
	}: {
		/** The widget's site key, which is public. */
		siteKey: string;
		/** The form's name, which the server checks: "sign-up" or "reset" for `server/account`. */
		action: string;
		/** The token when the check passes, and null when it has expired; the box then starts again. */
		onpass: (token: string | null) => void;
		/** The box cannot load or run here. Without it, the box says so itself. */
		onfail?: () => void;
		class?: string;
	} = $props();

	const uid = $props.id();
	let box = $state<HTMLElement | null>(null);
	let failed = $state(false);
	/** Under 300 px the wide box would make the page scroll sideways. */
	let narrow = $state(false);

	onMount(() => {
		let remove: (() => void) | undefined;
		let gone = false;
		let errors = 0;

		const fail = () => {
			if (gone || failed) return;
			failed = true;
			remove?.();
			onfail?.();
		};
		narrow = box!.clientWidth < 300;
		loadTurnstile().then((turnstile) => {
			if (gone) return;
			const id = turnstile.render(box!, {
				sitekey: siteKey,
				action,
				theme: document.documentElement.classList.contains("dark") ? "dark" : "light",
				language: turnstileLanguage(document.documentElement.lang),
				size: narrow ? "compact" : "flexible",
				"response-field": false,
				callback: (token: string) => onpass(token),
				"expired-callback": () => onpass(null),
				"unsupported-callback": fail,
				"error-callback": (code: unknown) => {
					// Turnstile tries again by itself after a passing trouble, but not with a wrong key, host or clock.
					if (++errors > 2 || /^(110[12]|200100|400)/.test(String(code))) fail();
					return true;
				},
			});
			if (!id) return fail();
			remove = () => turnstile.remove(id);
			if (failed) remove();
		}).catch(fail);

		return () => {
			gone = true;
			if (!failed) remove?.();
		};
	});
</script>

{#if !failed}
	<div data-slot="human-check" role="group" aria-labelledby="{uid}-text" class={cn("flex w-full flex-col gap-2", className)}>
		<p id="{uid}-text" role="status" class="text-sm">{kitText("human_check")}</p>
		<div bind:this={box} class={narrow ? "min-h-35" : "min-h-16.25"}></div>
	</div>
{:else if !onfail}
	<Notice tone="error" text={kitText("human_check_error_unavailable")} />
{/if}
