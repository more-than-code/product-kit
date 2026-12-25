<script lang="ts">
	import ChevronRight from "@lucide/svelte/icons/chevron-right";
	import { SvelteSet } from "svelte/reactivity";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { diffChanged, diffHunks, lineDiff, lineEndingsDiffer, visibleParts, type DiffItem, type DiffLine } from "./text-diff.js";

	/**
	 * What changed between two versions of a text, line by line, in one column. Long unchanged runs fold
	 * into a row that opens them. The text is shown as text, never as HTML or Markdown,
	 * and characters that would show nothing as their codes.
	 */
	let {
		before,
		after,
		label,
		words = false,
		context = 3,
		class: className,
	}: {
		before: string;
		after: string;
		/** What is compared, for a screen reader, such as the file's name. */
		label: string;
		/** Also marks the changed words inside a changed line, for prose. */
		words?: boolean;
		/** How many unchanged lines stay around a change. */
		context?: number;
		/** On the box: `font-sans` for prose, or a height with `overflow-y-auto`. */
		class?: string;
	} = $props();

	/** Rows drawn at a time, so a text of very many lines does not stall the page. */
	const ROWS = 2000;

	const lines = $derived(lineDiff(before, after, { words }));
	const items = $derived(diffHunks(lines, context));
	const endings = $derived(lineEndingsDiffer(before, after));

	// A new comparison starts folded and at the first rows again.
	const open = $derived.by(() => {
		void items;
		return new SvelteSet<DiffItem>();
	});
	let more = $derived.by(() => {
		void items;
		return 1;
	});
	const rows = $derived(items.flatMap((item) => (item.op === "fold" && open.has(item) ? [item, ...item.lines] : [item])));

	let box = $state<HTMLElement | null>(null);
	// A box that scrolls is a Tab stop, so the keyboard can scroll it. Not every browser does that itself.
	let scrolls = $state(false);
	$effect(() => {
		void [rows, more, className];
		if (!box) return;
		const el = box;
		const measure = () => (scrolls = /auto|scroll/.test(getComputedStyle(el).overflowY) && el.scrollHeight > el.clientHeight);
		measure();
		const watch = new ResizeObserver(measure);
		watch.observe(el);
		return () => watch.disconnect();
	});
	function showMore() {
		more++;
		// The last press takes the button away, and the focus with it.
		if (more * ROWS >= rows.length) box?.focus();
	}

	const LOOK = {
		same: { sign: "", row: "text-muted-foreground", mark: "" },
		add: { sign: "+", row: "bg-success/10", mark: "bg-success/25" },
		remove: { sign: "−", row: "bg-destructive/10", mark: "bg-destructive/25" },
	};
	const button =
		"text-muted-foreground hover:text-foreground focus-visible:outline-ring flex w-full items-center gap-1 px-2 py-1 text-left font-sans focus-visible:outline-2 focus-visible:-outline-offset-2 max-sm:min-h-11";
</script>

{#snippet shown(text: string)}{#each visibleParts(text) as part, i (i)}{#if part.codes}<span data-hidden class="bg-warning/20 text-foreground rounded-xs border px-0.5 font-mono text-[0.85em]">{part.text}</span>{:else}{part.text}{/if}{/each}{/snippet}

{#snippet row(line: DiffLine)}
	{@const look = LOOK[line.op]}
	<div data-op={line.op} class={cn("flex gap-2 px-2", look.row)}>
		<span class="w-[1ch] shrink-0 select-none font-semibold" aria-hidden="true">{look.sign}</span>
		<!-- One line without breaks: the box keeps the spaces of the text, so it would show ours too. -->
		<div class="min-w-0 flex-1 whitespace-pre-wrap wrap-anywhere">{#if line.op !== "same"}<span class="sr-only select-none">{kitText(line.op === "add" ? "diff_added" : "diff_removed")}{" "}</span>{/if}{#if line.words}{#each line.words as word, i (i)}{#if word.changed}<span data-changed class={cn("rounded-xs underline underline-offset-2", look.mark)}>{@render shown(word.text)}</span>{:else}{@render shown(word.text)}{/if}{/each}{:else}{#if line.text}{@render shown(line.text)}{:else}{"\u200b"}{/if}{/if}</div>
	</div>
{/snippet}

<!-- svelte-ignore a11y_no_noninteractive_tabindex (the keyboard scrolls the box) -->
<div
	bind:this={box}
	data-slot="text-diff"
	role="group"
	aria-label={label}
	tabindex={scrolls ? 0 : -1}
	class={cn("bg-card text-card-foreground overflow-clip rounded-lg border font-mono text-xs leading-5 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring", className)}
>
	{#if endings}
		<p class="text-muted-foreground px-2 py-1 font-sans">{kitText("diff_line_endings")}</p>
	{/if}
	{#if !diffChanged(lines)}
		{#if !endings}<p class="text-muted-foreground px-2 py-1 font-sans">{kitText("diff_none")}</p>{/if}
	{:else}
		{#each rows.slice(0, more * ROWS) as item, i (i)}
			{#if item.op === "fold"}
				<button type="button" aria-expanded={open.has(item)} class={cn(button, "bg-muted/50")} onclick={() => open.delete(item) || open.add(item)}>
					<ChevronRight class={cn("size-3.5 shrink-0", open.has(item) && "rotate-90")} aria-hidden="true" />
					{kitText("diff_unchanged", { count: item.lines.length })}
				</button>
			{:else}
				{@render row(item)}
			{/if}
		{/each}
		{#if rows.length > more * ROWS}
			<button type="button" class={cn(button, "border-t")} onclick={showMore}>{kitText("diff_more")}</button>
		{/if}
	{/if}
</div>
