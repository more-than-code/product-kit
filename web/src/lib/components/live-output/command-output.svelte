<script lang="ts">
	import { kitText } from "../i18n/kit-text.svelte.js";
	import CommandStep from "./command-step.svelte";
	import type { OutputReader } from "./output-reader.svelte.js";

	/** The body of a `LiveOutput` for commands: each with how it ended and what it printed. */
	let { reader }: { reader: OutputReader } = $props();
</script>

{#if reader.steps.length > 0}
	<ol data-slot="command-output" class="flex min-w-0 flex-col">
		{#each reader.steps as step (step.n)}<CommandStep {step} {reader} />{/each}
	</ol>
{:else}
	<p class="text-muted-foreground py-3 text-sm">{kitText(reader.ended ? "output_empty_ended" : "output_empty")}</p>
{/if}
