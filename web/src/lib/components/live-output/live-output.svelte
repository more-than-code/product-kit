<script lang="ts">
	import { tick, untrack, type Snippet } from "svelte";
	import ArrowDown from "@lucide/svelte/icons/arrow-down";
	import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
	import { Button } from "../button/index.js";
	import { createFormats } from "../i18n/format.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import { setFollow } from "./follow.js";
	import type { OutputReader, OutputState } from "./output-reader.svelte.js";
	import { STATE_TEXT, stateOf } from "./state.js";

	/**
	 * What a server prints while it prints it. The frame holds the header, scrolls inside its own
	 * height, follows the newest output until the person scrolls up, and says when the connection is
	 * lost. The body is `CommandOutput`, `LineOutput` or the product's own. It reads while it is shown.
	 */
	let {
		title,
		level = 2,
		reader,
		status,
		controls,
		children,
		class: className,
	}: {
		/** Names the panel: the server, or the job. */
		title: string;
		/** The heading level of the title: 3 where the panel stands under an `h2`. */
		level?: 1 | 2 | 3;
		reader: OutputReader;
		/** Beside the title: a badge with the state of the whole run. */
		status?: Snippet;
		/** At the end of the header: the time left, a button that ends it, filters. */
		controls?: Snippet;
		children: Snippet;
		/** Its height is at most 70% of the window's; a class such as `max-h-none h-full` changes that. */
		class?: string;
	} = $props();

	/** Nearer to the end than this counts as reading the newest output. */
	const NEAR_END_PX = 80;

	const formats = createFormats(() => document.documentElement.lang || "en");
	const id = $props.id();

	$effect(() => reader.start());

	let scroller = $state<HTMLElement | null>(null);
	let content = $state<HTMLElement | null>(null);
	let following = $state(true);
	/** Something came while the person was reading further up. */
	let behind = $state(false);
	let lastTop = 0;
	setFollow({
		get following() {
			return following;
		},
	});

	const nearEnd = (box: HTMLElement) => box.scrollHeight - box.scrollTop - box.clientHeight <= NEAR_END_PX;

	function follow(on: boolean) {
		following = on;
		if (on) behind = false;
	}

	function toEnd() {
		if (scroller && following) scroller.scrollTop = scroller.scrollHeight;
	}

	function onscroll() {
		if (!scroller) return;
		// Only an upward move leaves the newest output: more of it moves the end, not the person.
		if (nearEnd(scroller)) follow(true);
		else if (scroller.scrollTop < lastTop) follow(false);
		lastTop = scroller.scrollTop;
	}

	$effect(() => {
		void [reader.steps, reader.lines, reader.loaded, reader.ended];
		untrack(() => {
			if (!following) behind = true;
		});
		void tick().then(toEnd);
	});
	$effect(() => {
		if (!scroller || !content || typeof ResizeObserver === "undefined") return;
		const box = scroller;
		const watch = new ResizeObserver((entries) => {
			if (entries.some((entry) => entry.target === box)) toEnd();
			// The person opened something: they read that now, not the end.
			else if (following && !nearEnd(box)) follow(false);
		});
		watch.observe(box);
		watch.observe(content);
		return () => watch.disconnect();
	});

	const lostText = $derived.by(() => {
		if (reader.answeredAt === undefined) return kitText("output_lost");
		const time = formats.formatTime(reader.answeredAt, { hour: "numeric", minute: "2-digit", second: "2-digit" });
		return kitText("output_lost_at", { time });
	});

	/** Told once to a screen reader, instead of every line as it comes. */
	let news = $state("");
	let states: Map<number, OutputState> | undefined;
	$effect(() => {
		if (!reader.loaded) return;
		const next = new Map(reader.steps.map((step) => [step.n, stateOf(step, reader)]));
		const ends = [...next].filter(([n, state]) => state !== "running" && states && states.get(n) !== state);
		const last = ends.at(-1);
		// Only what happened while the person was here, and only the latest when much came at once.
		if (last) news = kitText("output_step_end", { n: last[0], state: kitText(STATE_TEXT[last[1]]) });
		states = next;
	});
	let wasLost = false;
	$effect(() => {
		if (reader.gone) news = kitText("output_gone");
		else if (reader.lost) news = kitText("output_lost");
		else if (wasLost) news = kitText("output_reconnected");
		else if (reader.ended && states) news = kitText("output_ended");
		wasLost = reader.lost;
	});
</script>

<section
	data-slot="live-output"
	aria-labelledby={id}
	class={cn("bg-background @container relative flex max-h-[70dvh] min-h-0 min-w-0 flex-col overflow-hidden rounded-lg border", className)}
>
	<p class="sr-only" role="status">{news}</p>
	<div data-slot="live-output-header" class="bg-muted/50 flex flex-wrap items-center gap-x-3.5 gap-y-2 border-b px-3.5 py-2.5">
		<svelte:element this={`h${level}`} {id} class="min-w-0 text-sm font-semibold wrap-anywhere">{title}</svelte:element>
		{@render status?.()}
		{#if controls}
			<div class="ml-auto flex min-w-0 flex-wrap items-center gap-x-3.5 gap-y-2 text-sm @max-[30rem]:ml-0 @max-[30rem]:w-full @max-[30rem]:justify-between">{@render controls()}</div>
		{/if}
	</div>
	{#if reader.lost || reader.gone}
		<div data-slot="live-output-notice" class="bg-warning/10 flex flex-wrap items-center gap-x-2 gap-y-1 border-b px-3.5 py-2 text-sm">
			<TriangleAlert class="text-warning size-4 shrink-0" aria-hidden="true" />
			<p class="min-w-0 flex-1">{reader.gone ? kitText("output_gone") : lostText}</p>
			{#if reader.lost}<Button variant="outline" size="sm" onclick={() => reader.refresh()}>{kitText("try_again")}</Button>{/if}
		</div>
	{/if}
	<div class="relative flex min-h-0 flex-1 flex-col">
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (the keyboard scrolls it) -->
		<div
			bind:this={scroller}
			{onscroll}
			data-slot="live-output-scroller"
			role="log"
			aria-live="off"
			aria-labelledby={id}
			tabindex="0"
			class="focus-visible:ring-ring/50 min-h-0 flex-1 overflow-y-auto overscroll-contain outline-none focus-visible:ring-3 focus-visible:ring-inset"
		>
			<div bind:this={content} class="px-3.5 pb-2">
				{#if reader.loaded}
					{@render children()}
					{#if reader.ended}<p data-slot="live-output-ended" class="text-muted-foreground border-t py-2.5 text-xs">{kitText("output_ended")}</p>{/if}
				{:else if !reader.gone}
					<p class="text-muted-foreground py-3 text-sm">{kitText("loading")}</p>
				{/if}
			</div>
		</div>
		{#if !following}
			<Button
				size="sm"
				variant={behind ? "default" : "outline"}
				class="absolute right-3.5 bottom-3 shadow-md"
				onclick={() => {
					follow(true);
					toEnd();
					scroller?.focus({ preventScroll: true });
				}}
			>
				<ArrowDown class="size-4" aria-hidden="true" />{kitText(behind ? "output_new_below" : "output_to_end")}
			</Button>
		{/if}
	</div>
</section>
