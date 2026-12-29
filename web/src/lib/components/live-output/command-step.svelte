<script lang="ts">
	import Diamond from "@lucide/svelte/icons/diamond";
	import CircleCheck from "@lucide/svelte/icons/circle-check";
	import LoaderCircle from "@lucide/svelte/icons/loader-circle";
	import OctagonX from "@lucide/svelte/icons/octagon-x";
	import SquareStop from "@lucide/svelte/icons/square-stop";
	import { elapsedText } from "../agent-progress/elapsed.js";
	import { Button } from "../button/index.js";
	import { CopyButton } from "../copy-button/index.js";
	import { createFormats } from "../i18n/format.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import { getFollow } from "./follow.js";
	import type { OutputReader, OutputStep } from "./output-reader.svelte.js";
	import { lastLines, shownOutput, type ShownOutput } from "./output-text.js";
	import { plainCommand } from "./plain-text.js";
	import { STATE_TEXT, stateOf } from "./state.js";

	/** One command of `CommandOutput`: what ran, how it ended, and what it printed. */
	let { step, reader }: { step: OutputStep; reader: OutputReader } = $props();

	/** A finished command shows this many of its last lines until the person opens it. */
	const SHORT = 12;

	const formats = createFormats(() => document.documentElement.lang || "en");
	const follow = getFollow();

	const LOOK = {
		running: { icon: LoaderCircle, tone: "text-info" },
		done: { icon: CircleCheck, tone: "text-success" },
		failed: { icon: OctagonX, tone: "text-destructive" },
		stopped: { icon: SquareStop, tone: "text-warning" },
		unknown: { icon: Diamond, tone: "text-warning" },
	} as const;

	const shown = $derived(stateOf(step, reader));
	const look = $derived(LOOK[shown]);
	const command = $derived(plainCommand(step.command));
	const output = $derived(shownOutput(step.output));
	const errors = $derived(shownOutput(step.errorOutput));
	const long = $derived(output.lines.length > SHORT || errors.lines.length > SHORT);

	let open = $state(false);
	const whole = $derived(open || !long || shown === "running");
	function toggle() {
		open = !open;
		if (open) follow?.opened();
	}
	let ran = false;
	$effect.pre(() => {
		// A command that ends while the person reads further up must not fold away under them.
		if (ran && shown !== "running" && follow && !follow.following) open = true;
		ran = shown === "running";
	});

	let now = $state(0);
	$effect(() => {
		if (shown !== "running" || !step.startedAt) return;
		const tick = () => (now = reader.serverNow());
		tick();
		const timer = setInterval(tick, 1000);
		return () => clearInterval(timer);
	});

	/** A short command's time to a tenth of a second, once it is known. */
	const spent = (ms: number) =>
		shown !== "running" && ms >= 0 && ms < 10_000 ? `${formats.formatNumber(ms / 1000, { maximumFractionDigits: 1 })}s` : elapsedText(ms);

	const detail = $derived.by(() => {
		const code = step.exitCode;
		const exit = shown !== "running" && typeof code === "number" && (code !== 0 || shown === "failed") ? kitText("output_exit", { code }) : "";
		const start = Date.parse(step.startedAt ?? "");
		const end = shown === "running" ? now : Date.parse(step.endedAt ?? "");
		const took = start > 0 && end > 0 ? spent(end - start) : "";
		return [exit, took].filter(Boolean);
	});

	const gapText = (gap: NonNullable<ShownOutput["gap"]>) =>
		gap.bytes === undefined ? kitText("output_left_out") : kitText("output_left_out_size", { size: formats.formatBytes(gap.bytes) });

	function copyOf(text: ShownOutput): string[] {
		const { lines, gap } = text;
		return gap ? [...lines.slice(0, gap.at), `[${gapText(gap)}]`, ...lines.slice(gap.at)] : lines;
	}
	// Read when it is copied: a running command's output changes each second and can be long.
	const copied = () => [command, ...copyOf(output), ...(errors.lines.length ? ["", `${kitText("output_error_label")}:`, ...copyOf(errors)] : [])].join("\n");

	let copyFailed = $state(false);
</script>

{#snippet block(text: ShownOutput)}
	{@const parts = text.gap ? [text.lines.slice(0, text.gap.at), text.lines.slice(text.gap.at)] : [text.lines]}
	{#each parts as lines, i}
		{#if i > 0 && text.gap}
			<p data-slot="output-gap" class="text-muted-foreground before:border-border after:border-border my-1.5 flex items-center gap-2.5 text-xs before:flex-1 before:border-t before:border-dashed after:flex-1 after:border-t after:border-dashed">{gapText(text.gap)}</p>
		{/if}
		{#if lines.length > 0}<pre class="font-mono text-xs/relaxed wrap-anywhere whitespace-pre-wrap">{lines.join("\n")}</pre>{/if}
	{/each}
{/snippet}

<li data-slot="output-step" data-state={shown} class="flex min-w-0 flex-col gap-1.5 border-b py-3 last:border-b-0">
	<div class="flex flex-wrap items-start gap-x-3 @min-[30rem]:flex-nowrap">
		<code class="min-w-0 flex-[1_0_100%] font-mono text-xs/relaxed font-semibold wrap-anywhere whitespace-pre-wrap @min-[30rem]:flex-1"
			><span class="text-muted-foreground font-normal select-none" aria-hidden="true">{"$ "}</span>{command}</code
		>
		<span data-slot="output-state" class={cn("inline-flex min-h-6 items-center gap-1.5 text-xs", look.tone)}>
			<look.icon class={cn("size-4 shrink-0", shown === "running" && !reader.lost && "motion-safe:animate-spin")} aria-hidden="true" />
			<span class="tabular-nums">{[kitText(STATE_TEXT[shown]), ...detail].join(" · ")}</span>
		</span>
		<div class="@max-[30rem]:ml-auto">
			<CopyButton
				iconOnly
				class="-my-1 max-sm:-my-2"
				label={kitText("output_copy")}
				tip={kitText("output_copy")}
				value={command}
				write={() => navigator.clipboard.writeText(copied())}
				onResult={(ok) => (copyFailed = !ok)}
			/>
		</div>
	</div>
	{#if copyFailed}<p class="text-muted-foreground text-xs" role="status">{kitText("copy_failed_by_hand")}</p>{/if}
	{#if long && shown !== "running"}
		{@const gap = output.gap ?? errors.gap}
		<Button variant="link" size="sm" class="self-start px-0" aria-expanded={whole} onclick={toggle}>
			{whole
				? kitText("output_show_last", { n: SHORT })
				: kitText(gap ? "output_show_kept" : "output_show_all", { n: output.lines.length + errors.lines.length })}
		</Button>
	{/if}
	{@render block(whole ? output : lastLines(output, SHORT))}
	{#if errors.lines.length > 0 || errors.gap}
		<p class="text-muted-foreground mt-1 text-xs">{kitText("output_error_label")}</p>
		{@render block(whole ? errors : lastLines(errors, SHORT))}
	{/if}
</li>
