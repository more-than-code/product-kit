<script lang="ts" module>
	import type { Snippet } from "svelte";
	import type { DictationOption } from "../dictation/index.js";
	import type { ChatSession } from "./chat-session.svelte.js";

	export type ChatComposerProps = {
		session: ChatSession;
		/** "Ask about Example". */
		placeholder?: string;
		/** The box's name for a screen reader. Default: "Message". */
		label?: string;
		/** The line above the box, always there: that it is an AI, and who gets the messages. */
		notice?: string | Snippet;
		/** What to add when the person says "Don't keep this chat" too late: how to have it deleted. */
		keepLate?: string | Snippet;
		/** The line under the box: "26 of 30 messages left today". */
		hint?: string;
		/** The server's own limit, in characters (Unicode code points, as Go counts runes). */
		maxLength?: number;
		/** The product's controls beside the box, before it and between it and Send. */
		before?: Snippet;
		after?: Snippet;
		/**
		 * A microphone in the box, where the browser has speech recognition: what the person says is written
		 * as they speak, and never sent by itself. The browser's maker may process the sound, so the
		 * product's privacy page says so first.
		 */
		dictation?: DictationOption;
		disabled?: boolean;
		/** When a resting chat is back. Default: the time, with the date when it is not today. */
		formatTime?: (at: number) => string;
	};
</script>

<script lang="ts">
	import ArrowUp from "@lucide/svelte/icons/arrow-up";
	import Square from "@lucide/svelte/icons/square";
	import { Button } from "../button/index.js";
	import { Dictation, DictationButton, DictationStatus } from "../dictation/index.js";
	import { cn } from "../../utils.js";
	import { createFormats } from "../i18n/format.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * Where the question is typed: grows with its text, Enter sends and Shift+Enter starts a line. One
	 * button sends, and stops the reply while one is written. The text lives in `session.draft`, so
	 * what is typed while a reply runs, or before the panel closes, stays.
	 */
	const formats = createFormats(() => document.documentElement.lang || "en");
	function backAt(at: number): string {
		const today = new Date(at).toDateString() === new Date().toDateString();
		return formats.formatTime(at, today ? {} : { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
	}

	let {
		session,
		placeholder,
		label,
		notice,
		keepLate,
		hint,
		maxLength,
		before,
		after,
		dictation = false,
		disabled = false,
		formatTime = backAt,
		class: className,
	}: ChatComposerProps & { class?: string } = $props();

	/** The count shows once this much of the limit is used. */
	const COUNT_FROM = 0.8;

	const keepText = {
		on: "chat_keep",
		chosen: "chat_keep_chosen",
		no: "chat_keep_no",
		late: "chat_keep_late",
		failed: "chat_keep_failed",
	} as const;

	/** "30 days", "30 天": with the space the kit's Chinese has between a number and a word. */
	const keepTime = $derived(
		formats.formatNumber(session.keepDays, { style: "unit", unit: "day", unitDisplay: "long" }).replace(/(\d)(\p{Script=Han})/u, "$1 $2")
	);

	const asking = $derived(session.keep === "on" || session.keep === "failed");
	/** On a phone the notice's links lie over the touch area of "Don't keep". One that the product placed itself stays there. */
	const NOTICE_LINKS =
		"max-sm:[&_:is(a,button):not(.absolute,.fixed,.sticky,.sr-only)]:relative max-sm:[&_:is(a,button):not(.absolute,.fixed,.sticky,.sr-only)]:z-1";

	const id = $props.id();
	const length = $derived([...session.draft.trim()].length);
	const over = $derived(maxLength !== undefined && length > maxLength);
	const counted = $derived(maxLength !== undefined && length >= maxLength * COUNT_FROM);
	const resting = $derived(session.restingUntil);
	const locked = $derived(disabled || resting !== undefined);

	let box = $state<HTMLTextAreaElement | null>(null);
	const mic = new Dictation({
		option: () => dictation,
		read: () => session.draft,
		write: (text) => (session.draft = text),
		element: () => box,
	});

	function send() {
		if (locked || over || mic.active) return;
		if (session.send(session.draft)) session.draft = "";
	}

	function onkeydown(event: KeyboardEvent) {
		// 229: Safari ends a word being composed (Chinese, Japanese) before this Enter reaches the page.
		if (event.key !== "Enter" || event.shiftKey || event.isComposing || event.keyCode === 229) return;
		event.preventDefault();
		send();
	}
</script>

<div data-slot="chat-composer" class={cn("shrink-0 px-3 pt-1 pb-3", className)}>
	{#if notice}
		<!-- With the line about keeping it reads as one block. -->
		<div class={cn("text-muted-foreground px-1 text-xs", session.keep === "off" && "pb-2", asking && NOTICE_LINKS)}>{#if typeof notice === "string"}{notice}{:else}{@render notice()}{/if}</div>
	{/if}
	{#if session.keep !== "off"}
		<!-- One region for the notice and what comes of the choice, so a screen reader hears the change. -->
		<div data-slot="chat-keep" class="text-muted-foreground px-1 pb-2 text-xs">
			<p role="status" class="inline">
				{kitText(keepText[session.keep], { time: keepTime })}
				{#if session.keep === "late" && keepLate}{#if typeof keepLate === "string"}{keepLate}{:else}{@render keepLate()}{/if}{/if}
			</p>
			{#if asking}
				<!-- Small to look at, 44 px to touch on a phone: down to the box, the rest over the notice. -->
				<Button
					variant="outline"
					size="xs"
					class="text-foreground relative ms-1 h-5.5 px-1.5 align-middle max-sm:min-h-0 max-sm:min-w-0 max-sm:after:absolute max-sm:after:inset-x-0 max-sm:after:-top-[15px] max-sm:after:-bottom-[9px]"
					aria-label={kitText("chat_keep_stop")}
					onclick={() => void session.forget()}>{kitText("chat_keep_button")}</Button
				>
			{/if}
		</div>
	{/if}
	<div
		class={cn(
			"border-input dark:bg-input/30 focus-within:border-ring focus-within:ring-ring/50 flex items-end gap-1.5 rounded-xl border p-1.5 transition-colors focus-within:ring-3",
			over && "border-destructive focus-within:border-destructive focus-within:ring-destructive/20",
			mic.active && "border-destructive ring-destructive/20 focus-within:border-destructive focus-within:ring-destructive/20 ring-3",
			locked && "opacity-60"
		)}
	>
		{@render before?.()}
		<!-- The copy under the box takes the text's height, and the box takes the copy's. -->
		<div class="grid max-h-48 min-w-0 flex-1 overflow-y-auto text-base md:text-sm">
			<div aria-hidden="true" class="invisible col-start-1 row-start-1 px-2 py-2.5 leading-6 wrap-anywhere whitespace-pre-wrap sm:py-1.5">{session.draft + "\u200b"}</div>
			<textarea
				bind:this={box}
				data-slot="chat-box"
				rows="1"
				bind:value={session.draft}
				{onkeydown}
				disabled={locked}
				readonly={mic.active}
				placeholder={resting === undefined ? placeholder : kitText("chat_back", { time: formatTime(resting) })}
				aria-label={label ?? kitText("chat_message")}
				aria-invalid={over || undefined}
				aria-describedby={hint || counted ? `${id}-under` : undefined}
				class="placeholder:text-muted-foreground col-start-1 row-start-1 h-full w-full resize-none overflow-hidden bg-transparent px-2 py-2.5 leading-6 wrap-anywhere outline-none disabled:cursor-not-allowed sm:py-1.5"
			></textarea>
		</div>
		{@render after?.()}
		{#if dictation && !locked}<DictationButton dictation={mic} size="icon-lg" />{/if}
		{#if session.busy}
			<Button size="icon-lg" aria-label={kitText("chat_stop")} title={kitText("chat_stop")} onclick={() => session.stop()}><Square class="fill-current" /></Button>
		{:else}
			<Button size="icon-lg" aria-label={kitText("chat_send")} title={kitText("chat_send")} disabled={locked || over || length === 0 || mic.active} onclick={send}><ArrowUp /></Button>
		{/if}
	</div>
	{#if dictation}<DictationStatus dictation={mic} class="px-1 pt-1.5" />{/if}
	{#if hint || counted}
		<div id="{id}-under" class="text-muted-foreground flex flex-wrap justify-between gap-x-3 px-1 pt-1.5 text-xs">
			<span>{hint}</span>
			{#if counted}
				<span class={cn("tabular-nums", over && "text-destructive")}>
					{kitText("chat_characters", { count: formats.formatNumber(length), max: formats.formatNumber(maxLength) })}
				</span>
			{/if}
		</div>
	{/if}
</div>
