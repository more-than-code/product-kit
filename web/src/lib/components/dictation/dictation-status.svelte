<script lang="ts">
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import type { Dictation } from "./dictation.svelte.js";

	/** Under the field: that the microphone is on, or why nothing was written. */
	let { dictation, class: className }: { dictation: Dictation; class?: string } = $props();

	const text = $derived(
		dictation.state !== "idle" ? kitText(`dictation_${dictation.state}`) : dictation.problem ? kitText(`dictation_${dictation.problem}`) : ""
	);
</script>

<!-- Always there, so a screen reader hears the text arrive. -->
<p data-slot="dictation-status" role="status" class={cn("text-muted-foreground flex items-center gap-1.5 text-xs wrap-anywhere empty:sr-only", className)}>
	{#if text}{#if dictation.active}<span aria-hidden="true" class={cn("bg-destructive size-2 shrink-0 rounded-full", dictation.state === "listening" && "motion-safe:animate-pulse")}></span>{/if}{text}{/if}
</p>
