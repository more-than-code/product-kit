<script lang="ts">
	import { visibleParts } from "./text-diff.js";

	/** Text that somebody else wrote, as text, with characters that would show nothing as their codes. */
	let { text }: { text: string } = $props();
</script>

{#each visibleParts(text) as part, i (i)}{#if part.codes}<span data-hidden class="bg-warning/20 text-foreground rounded-xs border px-0.5 font-mono text-[0.85em]">{part.text}</span>{:else}{part.text}{/if}{/each}
