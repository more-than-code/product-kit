<script lang="ts">
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { inOrder } from "../sign-in/providers.js";
	import { providerName } from "./methods.js";

	/**
	 * The help text on having more than one way in to an account, for the product's help page: how to add one, which email
	 * the product shows, and that two accounts are never merged. Four `h2` sections; the page has its own `h1`.
	 */
	let {
		providers,
		class: className,
	}: {
		/** The outside sign-ins the product offers (`["google", "github"]`), as for `SignInMethodsCard`. */
		providers: readonly string[];
		class?: string;
	} = $props();

	const ways = $derived([...inOrder(providers).map(providerName), kitText("methods_help_password")].join(kitText("methods_comma")));
	const sections = $derived([
		[kitText("methods_help_ways_title"), kitText("methods_help_ways", { ways })],
		[kitText("methods_help_add_title"), kitText("methods_help_add")],
		[kitText("methods_help_main_title"), kitText("methods_help_main")],
		[kitText("methods_help_two_title"), kitText("methods_help_two")],
	]);
</script>

<div data-slot="sign-in-methods-help" class={cn("flex max-w-prose flex-col gap-6", className)}>
	{#each sections as [title, text], i (i)}
		<section class="flex flex-col gap-1">
			<h2 class="text-lg font-semibold">{title}</h2>
			<p>{text}</p>
		</section>
	{/each}
</div>
