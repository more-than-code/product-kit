<script lang="ts">
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import VisibleText from "../text-diff/visible-text.svelte";
	import { getApprovalView } from "./view.svelte.js";

	/**
	 * What someone says a request is for, set apart from the facts as their words: a rule down its side,
	 * who wrote it and that nobody checked it (README, "Approve pages"). It goes after the facts. The text
	 * is shown as text, never as HTML, Markdown or a link, and characters that print nothing or turn the
	 * line around show as their codes. The compact view leaves it out.
	 */
	let {
		text,
		by,
		title,
		class: className,
	}: {
		/** Their words. Without any it says that no reason was given. */
		text: string | null | undefined;
		/** Who wrote it, as it reads inside a sentence. Default "the agent". */
		by?: string;
		/** Default "What the agent says it is for". */
		title?: string;
		class?: string;
	} = $props();

	const view = getApprovalView();
	const name = $derived(by ?? kitText("approval_claim_agent"));
	const words = $derived(text?.trim());
</script>

{#if !view?.compact}
	<div data-slot="approval-claim" class={cn("flex flex-col gap-2 text-sm", className)}>
		<p class="font-medium wrap-anywhere"><VisibleText text={title ?? kitText("approval_claim_title", { name })} /></p>
		{#if words}
			<div class="border-l-4 border-border pl-3">
				<blockquote dir="auto" class="whitespace-pre-wrap wrap-anywhere"><VisibleText text={words} /></blockquote>
				<p class="mt-1 text-xs text-muted-foreground wrap-anywhere"><VisibleText text={kitText("approval_claim_by", { name })} /></p>
			</div>
		{:else}
			<p class="text-muted-foreground">{kitText("approval_claim_none")}</p>
		{/if}
	</div>
{/if}
