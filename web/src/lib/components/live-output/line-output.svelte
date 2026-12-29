<script lang="ts">
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import { createFormats } from "../i18n/format.js";
	import type { OutputLine, OutputReader } from "./output-reader.svelte.js";
	import { plainOutput } from "./plain-text.js";

	/** The body of a `LiveOutput` for a log: one line under the other, with its source, and its level when it warns. */
	let {
		reader,
		show,
	}: {
		reader: OutputReader;
		/** The product's filter: whether to show this line. */
		show?: (line: OutputLine) => boolean;
	} = $props();

	const formats = createFormats(() => document.documentElement.lang || "en");
	const LEVELS = {
		error: { word: "output_error_level", tone: "text-destructive" },
		warn: { word: "output_warn_level", tone: "text-warning" },
	} as const;
	const lines = $derived(show ? reader.lines.filter(show) : reader.lines);
</script>

{#if reader.dropped > 0}
	<p class="text-muted-foreground border-b py-2 text-xs">{kitText("output_dropped", { n: formats.formatNumber(reader.dropped) })}</p>
{/if}
{#if lines.length > 0}
	<div data-slot="line-output" class="py-2 font-mono text-xs/relaxed">
		{#each lines as line (line.n)}
			{@const level = line.level === "error" || line.level === "warn" ? LEVELS[line.level] : undefined}
			<p data-slot="output-line" data-level={line.level} class="py-0.5 wrap-anywhere whitespace-pre-wrap"
				>{#if level}<span class={cn("font-semibold", level.tone)}>{kitText(level.word)}</span>{" "}{/if}{#if line.source}<span class="text-muted-foreground"
						>{plainOutput(line.source)}</span
					>{" "}{/if}{plainOutput(line.text)}</p
			>
		{/each}
	</div>
{:else}
	<p class="text-muted-foreground py-3 text-sm">
		{kitText(reader.lines.length > 0 ? "output_no_match" : reader.ended ? "output_empty_ended" : "output_empty")}
	</p>
{/if}
