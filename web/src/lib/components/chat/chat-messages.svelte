<script lang="ts" module>
	import type { Snippet } from "svelte";
	import type { MarkdownOptions } from "../markdown/index.js";
	import type { ChatMessage, ChatProblem, ChatSession } from "./chat-session.svelte.js";
	import type { ChatLinks } from "./links.js";

	/** What a card gets of one finished tool call. The output is the server's; its text is still data. */
	export type ChatCard = { callId: string; name: string; input: unknown; output: unknown; message: ChatMessage; latest: boolean };

	export type ChatMessagesProps = {
		session: ChatSession;
		/** Shown before the first message: what the assistant can help with. */
		intro?: string | Snippet;
		/** Questions to start with, sent as they are when pressed. */
		starters?: readonly string[];
		/** The words for a running tool call, such as "Checking readiness"; `undefined` for none. */
		toolLabel?: (tool: string, input: unknown) => string | undefined;
		/** What to show for a finished call, by tool name. A tool with no card shows nothing. */
		cards?: Record<string, Snippet<[ChatCard]>>;
		/** Links a reply may open. Default: the product's own pages (`["self"]`). */
		links?: ChatLinks;
		/** Changes how replies are written, on purpose: `images` and `link` here replace the safe defaults. */
		markdown?: MarkdownOptions;
		/** The product's own sentence for a problem; `undefined` keeps the kit's. */
		problemText?: (problem: ChatProblem) => string | undefined;
		/** Another way on, inside a problem's box: "Send a report instead". */
		problemActions?: Snippet<[ChatProblem]>;
	};
</script>

<script lang="ts">
	import { tick } from "svelte";
	import { AgentProgress, currentAction } from "../agent-progress/index.js";
	import { Button } from "../button/index.js";
	import { Markdown } from "../markdown/index.js";
	import { Notice } from "../notice/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { messageText, type ChatEnd } from "./chat-session.svelte.js";
	import { linkRule } from "./links.js";

	/**
	 * The conversation: questions, replies as they are written, what the agent is doing, and how a
	 * reply ended when it is not whole. It scrolls inside the height its container gives it and
	 * follows the newest line until the person scrolls up. A reply shows no picture and opens only
	 * the links in `links`.
	 */
	let {
		session,
		intro,
		starters = [],
		toolLabel = () => undefined,
		cards = {},
		links = ["self"],
		markdown,
		problemText,
		problemActions,
		class: className,
	}: ChatMessagesProps & { class?: string } = $props();

	/** Nearer to the end than this counts as reading the newest line. */
	const NEAR_END_PX = 80;
	/** Left above a card that is taller than the view. */
	const CARD_GAP_PX = 16;

	const options = $derived<MarkdownOptions>({ images: "omit", link: linkRule(links, location.href), ...markdown });
	const last = $derived(session.messages.at(-1));
	const reply = $derived(last?.role === "assistant" ? last : undefined);

	const END_TEXT = { stopped: "chat_stopped", deadline: "chat_timeout", length: "chat_length", error: "chat_failed" } as const;

	type Shown = { kind: "text"; text: string } | { kind: "card"; card: ChatCard; body: Snippet<[ChatCard]> };

	function shown(message: ChatMessage): Shown[] {
		return message.parts.flatMap((part): Shown[] => {
			if (part.type === "text") return part.text.trim() ? [{ kind: "text", text: part.text }] : [];
			if (!part.type.startsWith("tool-") || !("toolCallId" in part) || part.state !== "output-available") return [];
			const name = part.type.slice("tool-".length);
			if (!Object.hasOwn(cards, name)) return [];
			const card = { callId: part.toolCallId, name, input: part.input, output: part.output, message, latest: message === last };
			return [{ kind: "card", card, body: cards[name]! }];
		});
	}

	/** The line under a reply that is not whole; a failure of the last one is the problem's box instead. */
	function endNote(message: ChatMessage, empty: boolean, before: ChatMessage | undefined): string | undefined {
		if (message === last && (session.busy || session.problem)) return undefined;
		const end: ChatEnd | undefined = message.metadata?.end;
		if (end && end !== "refused") return kitText(END_TEXT[end]);
		// The person asked nothing in a follow-up, so they are not told to ask again.
		return empty && before?.metadata?.followUp === undefined ? kitText("chat_empty") : undefined;
	}

	const PROBLEM_TEXT = { failed: "chat_failed", limit: "chat_limit", busy: "chat_busy", too_long: "chat_too_long", signed_out: "chat_ended" } as const;
	const FOLLOW_UP_TEXT = {
		failed: "chat_follow_failed",
		limit: "chat_follow_limit",
		busy: "chat_follow_busy",
		too_long: "chat_follow_failed",
		signed_out: "chat_follow_ended",
	} as const;
	/** A conversation that is full: only a new one helps, so it has no Try again. */
	const full = (problem: ChatProblem) => problem.code === "chat_limit" && problem.until === undefined;
	/** The limits of `server/guardrail` and `server/visitorchat` that have a sentence of their own. */
	function limitText(problem: ChatProblem) {
		if (full(problem)) return "chat_limit_conversation";
		if (problem.until === undefined) return undefined;
		if (problem.code === "chat_resting") return "chat_limit_budget";
		if (problem.code === "chat_network_limit") return "chat_limit_network";
		return undefined;
	}
	const problemWords = (problem: ChatProblem) => {
		const followUp = problem.followUp !== undefined;
		if (rested(problem)) return kitText(followUp ? "chat_follow_rested" : "chat_rested");
		return problemText?.(problem) ?? kitText(followUp ? FOLLOW_UP_TEXT[problem.kind] : (limitText(problem) ?? PROBLEM_TEXT[problem.kind]));
	};
	/** A limit that has passed: the question it refused can be sent now. */
	const rested = (problem: ChatProblem) => problem.until !== undefined && session.restingUntil === undefined;
	const canRetry = (problem: ChatProblem) => (problem.kind === "failed" || problem.kind === "busy" || problem.kind === "limit") && !full(problem) && session.restingUntil === undefined;

	let scroller = $state<HTMLElement | null>(null);
	let content = $state<HTMLElement | null>(null);
	let following = true;
	let lastTop = 0;

	/** Where a change that waits in the last reply begins: the person reads it from its top, not from its buttons. */
	function cardTop(box: HTMLElement): number {
		if (last?.role !== "assistant") return Infinity;
		const card = [...box.querySelectorAll('[data-slot="chat-reply"]')].at(-1)?.querySelector('[data-slot="chat-action"][data-state="waiting"]');
		return card ? box.scrollTop + card.getBoundingClientRect().top - box.getBoundingClientRect().top - CARD_GAP_PX : Infinity;
	}

	function toEnd() {
		if (!scroller || !following) return;
		const top = cardTop(scroller);
		// Never back up: the person may have read on to the buttons.
		if (top < scroller.scrollHeight - scroller.clientHeight) scroller.scrollTop = Math.max(scroller.scrollTop, top);
		else scroller.scrollTop = scroller.scrollHeight;
	}

	function onscroll() {
		if (!scroller) return;
		const { scrollTop, scrollHeight, clientHeight } = scroller;
		// Only an upward move leaves the newest line: a reply that grows moves the end, not the person.
		if (scrollHeight - scrollTop - clientHeight <= NEAR_END_PX) following = true;
		else if (scrollTop < lastTop) following = false;
		lastTop = scrollTop;
	}

	$effect(() => {
		// The person's own question always comes into view.
		if (session.busy) following = true;
	});
	$effect(() => {
		void [session.messages, session.busy, session.problem];
		void tick().then(toEnd);
	});
	$effect(() => {
		if (!scroller || !content || typeof ResizeObserver === "undefined") return;
		const watch = new ResizeObserver(toEnd);
		watch.observe(scroller);
		watch.observe(content);
		return () => watch.disconnect();
	});

	/** Told once to a screen reader, instead of every word as it is written. */
	let ready = $state("");
	let wasBusy = false;
	/** The last reply when the question went out: a follow-up with nothing to add leaves it the last one. */
	let old: ChatMessage | undefined;
	$effect(() => {
		const { busy } = session;
		if (busy && !wasBusy) old = session.messages.filter((message) => message.role === "assistant").at(-1);
		if (busy !== wasBusy) ready = !busy && !session.problem && reply && reply !== old && !reply.metadata?.end ? kitText("chat_answer_ready") : "";
		wasBusy = busy;
	});
</script>

<div data-slot="chat-messages" class={cn("@container relative flex min-h-0 flex-1 flex-col", className)}>
	<p class="sr-only" role="status">{ready}</p>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex (the keyboard scrolls it) -->
	<div
		bind:this={scroller}
		{onscroll}
		role="log"
		aria-live="off"
		aria-label={kitText("chat_messages")}
		tabindex="0"
		class="focus-visible:ring-ring/50 min-h-0 flex-1 overflow-y-auto overscroll-contain outline-none focus-visible:ring-3 focus-visible:ring-inset"
	>
		<div bind:this={content} class="flex flex-col gap-4 px-4 py-4">
			{#if !last}
				{#if typeof intro === "string"}<p class="text-muted-foreground text-sm">{intro}</p>{:else}{@render intro?.()}{/if}
				{#if starters.length > 0}
					<div class="flex flex-col items-start gap-2">
						{#each starters as starter (starter)}
							<Button
								variant="outline"
								class="h-auto max-w-full py-2 text-left whitespace-normal"
								disabled={session.restingUntil !== undefined}
								onclick={() => session.send(starter)}>{starter}</Button
							>
						{/each}
					</div>
				{/if}
			{/if}

			<!-- By place: the list only grows at its end, and a server's repeated id must not break the page. -->
			{#each session.messages as message, i}
				{#if message.role === "user" && message.metadata?.followUp !== undefined}
					<!-- The program's note, not the person's words: the card it is about shows what happened. -->
				{:else if message.role === "user"}
					<div data-slot="chat-question" class="flex flex-col items-end gap-1 self-end @md:max-w-[85%]">
						<p class="bg-muted max-w-full rounded-2xl rounded-br-sm px-3.5 py-2 text-sm wrap-anywhere whitespace-pre-wrap">{messageText(message)}</p>
						{#if message.metadata?.unsent}<p class="text-muted-foreground text-xs">{kitText("chat_unsent")}</p>{/if}
					</div>
				{:else}
					{@const parts = shown(message)}
					{@const note = endNote(message, parts.length === 0, session.messages[i - 1])}
					{#if parts.length > 0 || note}
						<div
							data-slot="chat-reply"
							data-end={message.metadata?.end}
							class={cn("flex min-w-0 flex-col gap-3 text-sm", message.metadata?.end === "refused" && "bg-muted rounded-lg border px-3.5 py-2.5")}
						>
							{#each parts as part}
								{#if part.kind === "text"}
									<Markdown source={part.text} {options} demoteHeadings class="wrap-anywhere" />
								{:else}
									{#key part.card.callId}<div data-slot="chat-card" class="min-w-0">{@render part.body(part.card)}</div>{/key}
								{/if}
							{/each}
							{#if note}<p class="text-muted-foreground italic">{note}</p>{/if}
						</div>
					{/if}
				{/if}
			{/each}

			{#if session.busy}
				<AgentProgress action={reply && currentAction(reply.parts, toolLabel)} idle={kitText("chat_responding")} since={session.since} />
			{:else if session.problem}
				{@const problem = session.problem}
				<Notice tone="warning">
					<div class="whitespace-normal">
						<p>{problemWords(problem)}</p>
						{#if canRetry(problem) || problemActions}
							<div class="mt-2 flex flex-wrap gap-2">
								{#if canRetry(problem)}<Button variant="outline" size="sm" onclick={() => session.retry()}>{kitText("try_again")}</Button>{/if}
								{@render problemActions?.(problem)}
							</div>
						{/if}
					</div>
				</Notice>
			{/if}
		</div>
	</div>
</div>
