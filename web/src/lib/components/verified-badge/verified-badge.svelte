<script lang="ts">
	import BadgeCheck from "@lucide/svelte/icons/badge-check";
	import { HelpTip } from "../help-tip/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { verifiedText, type Verified } from "./verified.js";

	/**
	 * The check mark after the name of a verified organization, wherever the name shows. Its tip says
	 * what was proved, and opens as every `HelpTip` does, by tap too. An organization that is not
	 * verified shows nothing. Colour: the product's `--color-info`.
	 */
	let {
		verified,
		class: className,
	}: {
		/** What was proved; `null` or left out for an organization that is not verified. */
		verified?: Verified | null;
		class?: string;
	} = $props();
</script>

<!-- The negative margins keep the line as high as the name alone, and the area to tap stays. It then
     lies over the end of the name, so it never gets a background. -->
{#if verified}
	<HelpTip
		label={kitText("verified")}
		text={verifiedText(verified)}
		class={cn(
			"text-info hover:text-info aria-expanded:text-info -my-1 max-sm:-mx-2.5 max-sm:-my-3",
			"hover:bg-transparent aria-expanded:bg-transparent dark:hover:bg-transparent",
			className
		)}
	>
		{#snippet icon()}<BadgeCheck class="size-4" aria-hidden="true" data-slot="verified-badge" />{/snippet}
	</HelpTip>
{/if}
