<script lang="ts">
	// The live output panel with a body, a status and controls, as a product puts it together.
	import { Button } from "../lib/components/button/index.js";
	import { CommandOutput, LineOutput, LiveOutput, type OutputLine, type OutputReader } from "../lib/components/live-output/index.js";

	let { reader, body = "commands", show }: { reader: OutputReader; body?: "commands" | "lines"; show?: (line: OutputLine) => boolean } = $props();
</script>

<LiveOutput title="example-host" {reader}>
	{#snippet status()}<span>Open</span>{/snippet}
	{#snippet controls()}<Button size="sm">End now</Button>{/snippet}
	{#if body === "commands"}<CommandOutput {reader} />{:else}<LineOutput {reader} {show} />{/if}
</LiveOutput>
