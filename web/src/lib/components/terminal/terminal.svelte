<script lang="ts">
	import "@xterm/xterm/css/xterm.css";
	import { onMount, tick } from "svelte";
	// Under another name: the built types of this component are called Terminal.
	import type { Terminal as Xterm } from "@xterm/xterm";
	import ArrowDown from "@lucide/svelte/icons/arrow-down";
	import ArrowLeft from "@lucide/svelte/icons/arrow-left";
	import ArrowRight from "@lucide/svelte/icons/arrow-right";
	import ArrowUp from "@lucide/svelte/icons/arrow-up";
	import { Button } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import { guardAnswers, SAFE_OPTIONS } from "./answers.js";
	import { fittingSize, heightAboveKeyboard, type TerminalSize } from "./fit.js";
	import PasteDialog from "./paste-dialog.svelte";
	import { terminalTheme, TOKENS, type Token } from "./theme-colors.js";
	import { scrollByTouch } from "./touch-scroll.js";
	import { arrowKey, cleanPaste, hasLineBreak, isHiddenPaste, isInsertedPaste, pasteSequence, withCtrl, type Arrow } from "./typed-text.js";

	/**
	 * A terminal the person types in. It draws the bytes a remote shell sends and hands back the bytes to
	 * send there; the product moves both. What the other side sends is only drawn: no link, no clipboard,
	 * no title, no change of colours (`answers.ts`). It fills its box, so the box needs a height.
	 */
	let {
		label,
		onType,
		onSize,
		onDrawn,
		screenReader = $bindable(false),
		class: className,
	}: {
		/** Names the terminal for a screen reader: the host, for example. */
		label: string;
		/** Bytes to send: keys, pasted text, and the terminal's own answers to a program. */
		onType: (bytes: Uint8Array) => void;
		/** The size, once it is known and each time it changes. */
		onSize?: (size: TerminalSize) => void;
		/** How many bytes of what `write` got are drawn now, so the product can hold back a program that prints a lot. */
		onDrawn?: (count: number) => void;
		/** Reads the output to a screen reader. The person switches it; bind it to remember the choice. */
		screenReader?: boolean;
		class?: string;
	} = $props();

	const SCROLLBACK_LINES = 5000;
	const FONT_PX = 13;
	const PHONE_FONT_PX = 12;
	/** Aborts a half-sent sequence, then resets everything, in its place among the bytes. */
	const RESET = new Uint8Array([0x18, 0x1b, 0x63]);
	const TOKEN_CLASS: Record<Token, string> = {
		background: "text-background",
		foreground: "text-foreground",
		"muted-foreground": "text-muted-foreground",
		primary: "text-primary",
		destructive: "text-destructive",
		success: "text-success",
		warning: "text-warning",
		info: "text-info",
	};

	const uid = $props.id();
	const encoder = new TextEncoder();

	let root = $state<HTMLElement | null>(null);
	let box = $state<HTMLElement | null>(null);
	let probe = $state<HTMLElement | null>(null);
	let hint = $state<HTMLElement | null>(null);
	let term = $state.raw<Xterm | null>(null);
	/** The words xterm.js has of its own, the same for every terminal of the page. */
	let strings: (typeof Xterm)["strings"] | undefined;
	let failed = $state(false);
	let ctrl = $state(false);
	/** The text to ask about, or undefined while nothing is asked. */
	let asked = $state<string | undefined>();
	let clipboardRefused = $state(false);

	/** Until xterm.js is loaded, what the product wants drawn waits here. */
	let waiting: ((term: Xterm) => void)[] = [];
	/** One entry for each write that is not drawn yet, in order: whether it is old output. */
	const drawing: boolean[] = [];

	/** Draws bytes from the other side. `old` is output that was shown before: a program's questions in it get no answer again. */
	export function write(bytes: Uint8Array, { old = false }: { old?: boolean } = {}): void {
		draw(bytes, old, () => onDrawn?.(bytes.length));
	}

	/** An empty terminal, after everything written so far. */
	export function reset(): void {
		draw(RESET, true, (to) => {
			// Two modes that xterm.js keeps as options, which a reset leaves alone.
			to.options.convertEol = false;
			to.options.cursorBlink = false;
		});
	}

	/** Puts the focus in the terminal. */
	export function focus(): void {
		whenLoaded((to) => to.focus());
	}

	function whenLoaded(run: (term: Xterm) => void) {
		if (term) run(term);
		else waiting.push(run);
	}

	function draw(bytes: Uint8Array, old: boolean, done: (term: Xterm) => void) {
		whenLoaded((to) => {
			drawing.push(old);
			to.write(bytes, () => {
				drawing.shift();
				done(to);
			});
		});
	}

	const send = (data: string) => onType(encoder.encode(data));

	/** From a key, on the keyboard or in the row. */
	function typed(data: string) {
		if (isHiddenPaste(data)) return paste(data);
		// An answer to a program and a report of the mouse are no keys: Ctrl waits for the next key.
		const next = ctrl ? withCtrl(data) : data;
		if (next !== data || data.length === 1) ctrl = false;
		send(next);
	}

	function press(data: string) {
		typed(data);
		term?.scrollToBottom();
	}

	function pressArrow(arrow: Arrow) {
		press(arrowKey(arrow, term?.modes.applicationCursorKeysMode ?? false));
	}

	/** Every way of pasting ends here. */
	function paste(text: string) {
		const clean = cleanPaste(text);
		if (!clean) return;
		if (hasLineBreak(clean) && !term?.modes.bracketedPasteMode) {
			clipboardRefused = false;
			asked = clean;
		} else sendPaste(clean);
	}

	function sendPaste(text: string) {
		send(pasteSequence(text, term?.modes.bracketedPasteMode ?? false));
		term?.scrollToBottom();
	}

	async function pasteFromClipboard() {
		let text: string;
		try {
			text = await navigator.clipboard.readText();
		} catch {
			// Not allowed, or not in this browser: the person pastes into a field instead.
			clipboardRefused = true;
			asked = "";
			return;
		}
		paste(text);
	}

	const PASTE_INPUTS = ["insertFromPaste", "insertFromPasteAsQuotation", "insertFromDrop", "insertFromYank"];

	/** Takes text that would get past the paste rules before xterm.js sees it. */
	function interceptPaste(target: HTMLElement): () => void {
		const take = (event: Event, text: string | null | undefined) => {
			event.preventDefault();
			event.stopPropagation();
			if (text) paste(text);
		};
		const listeners: [string, (event: never) => void][] = [
			["paste", (event: ClipboardEvent) => take(event, event.clipboardData?.getData("text/plain"))],
			["drop", (event: DragEvent) => take(event, event.dataTransfer?.getData("text/plain"))],
			[
				"beforeinput",
				(event: InputEvent) => {
					const text = event.data ?? event.dataTransfer?.getData("text/plain");
					if (PASTE_INPUTS.includes(event.inputType) || (event.inputType === "insertText" && isInsertedPaste(text ?? ""))) take(event, text);
				},
			],
			[
				"input",
				() => {
					// Composed text can't be refused, so control characters are taken out before xterm.js reads the field.
					const field = term?.textarea;
					if (field && cleanPaste(field.value) !== field.value) field.value = cleanPaste(field.value);
				},
			],
		];
		for (const [name, listener] of listeners) target.addEventListener(name, listener as EventListener, true);
		return () => {
			for (const [name, listener] of listeners) target.removeEventListener(name, listener as EventListener, true);
		};
	}

	/** The two keys that are the page's, not the shell's. `false` keeps a key from the shell. */
	function pageKey(event: KeyboardEvent): boolean {
		if (!event.ctrlKey || !event.shiftKey || event.altKey || event.metaKey) return true;
		const leaves = event.key === "Enter";
		const copies = event.code === "KeyC" && !!term?.hasSelection();
		if (!leaves && !copies) return true;
		event.preventDefault();
		if (event.type === "keydown") {
			if (leaves) hint?.focus();
			// Refused by the browser: the text is still selected, and its menu can copy it.
			else void navigator.clipboard?.writeText(term!.getSelection()).catch(() => {});
		}
		return false;
	}

	/** The size the product knows. */
	let told: TerminalSize | undefined;

	function fit() {
		if (!root || !box || !term) return;
		const height = heightAboveKeyboard(root);
		root.style.maxHeight = height === undefined ? "" : `${height}px`;
		const size = fittingSize(term, box);
		// Asking for the size it has makes xterm.js measure its font, which it can't while it is hidden.
		if (!size) return term.resize(term.cols, term.rows);
		term.resize(size.cols, size.rows);
		if (size.cols === told?.cols && size.rows === told.rows) return;
		told = size;
		onSize?.(size);
	}

	onMount(() => {
		const undo: (() => void)[] = [];
		let gone = false;
		void start().catch(() => (failed = !gone));

		async function start() {
			const { Terminal } = await import("@xterm/xterm");
			if (gone || !box || !probe) return;
			const style = getComputedStyle(probe);
			const made = new Terminal({
				...SAFE_OPTIONS,
				fontFamily: style.fontFamily || "monospace",
				fontSize: window.innerWidth < 640 ? PHONE_FONT_PX : FONT_PX,
				minimumContrastRatio: 4.5,
				scrollback: SCROLLBACK_LINES,
				screenReaderMode: screenReader,
				theme: terminalTheme(probe),
			});
			undo.push(() => made.dispose());
			const answers = guardAnswers(made, () => drawing[0] ?? false);
			made.attachCustomKeyEventHandler(pageKey);
			made.onData((data) => {
				if (!answers.dropped(data)) typed(data);
			});
			// Reports of the mouse in the oldest form: bytes, not text.
			made.onBinary((data) => onType(Uint8Array.from(data, (char) => char.charCodeAt(0))));
			undo.push(interceptPaste(box));
			made.open(box);
			made.textarea?.setAttribute("aria-describedby", `${uid}-hint`);
			undo.push(scrollByTouch(made, box));
			strings = Terminal.strings;
			term = made;

			const colors = () => probe && (made.options.theme = terminalTheme(probe));
			const themes = new MutationObserver(colors);
			themes.observe(document.documentElement, { attributes: true, attributeFilter: ["class", "data-theme"] });
			undo.push(() => themes.disconnect());
			const sizes = new ResizeObserver(fit);
			sizes.observe(box);
			undo.push(() => sizes.disconnect());
			const view = window.visualViewport;
			view?.addEventListener("resize", fit);
			view?.addEventListener("scroll", fit);
			undo.push(() => {
				view?.removeEventListener("resize", fit);
				view?.removeEventListener("scroll", fit);
			});

			fit();
			for (const run of waiting.splice(0)) run(made);
		}

		return () => {
			gone = true;
			waiting = [];
			for (const step of undo.reverse()) step();
			term = null;
		};
	});

	$effect(() => {
		term?.textarea?.setAttribute("aria-label", kitText("terminal_input", { name: label }));
		if (strings) strings.tooMuchOutput = kitText("terminal_too_much");
	});
	$effect(() => {
		if (term) term.options.screenReaderMode = screenReader;
	});

	const ARROWS = [
		{ arrow: "left", icon: ArrowLeft, text: "terminal_left" },
		{ arrow: "up", icon: ArrowUp, text: "terminal_up" },
		{ arrow: "down", icon: ArrowDown, text: "terminal_down" },
		{ arrow: "right", icon: ArrowRight, text: "terminal_right" },
	] as const;

	/** A press must not take the focus from the terminal: the phone's keyboard would close. */
	const keepFocus = (event: MouseEvent) => event.preventDefault();
	const KEY = "min-h-11 min-w-11 flex-1 px-1 font-mono text-xs";
</script>

<section
	bind:this={root}
	data-slot="terminal"
	aria-label={label}
	class={cn("bg-background has-[textarea:focus]:border-ring flex h-full min-h-0 min-w-0 flex-col overflow-hidden rounded-lg border", className)}
>
	<div bind:this={probe} hidden class="font-mono">
		{#each TOKENS as token (token)}<span data-token={token} class={TOKEN_CLASS[token]}></span>{/each}
	</div>
	{#if failed}<p role="alert" class="p-3 text-sm">{kitText("terminal_load_failed")}</p>{/if}
	<div class="min-h-0 min-w-0 flex-1 overflow-hidden p-2 pr-0">
		<!-- 16 px in the field that xterm.js types into: with less, iOS zooms the page when it opens the keyboard. -->
		<div
			bind:this={box}
			data-slot="terminal-screen"
			class="h-full w-full touch-pinch-zoom overflow-hidden [&_.xterm-helper-textarea]:text-base!"
		></div>
	</div>
	<!-- For a phone at any width, and a narrow window: keys that a phone's keyboard does not have. -->
	<div
		data-slot="terminal-keys"
		role="group"
		aria-label={kitText("terminal_keys")}
		class="bg-muted/50 flex flex-wrap gap-0.5 border-t p-0.5 sm:hidden pointer-coarse:flex"
	>
		<Button variant="outline" class={KEY} onmousedown={keepFocus} onclick={() => press("\x1b")}><kbd class="font-sans">Esc</kbd></Button>
		<Button variant="outline" class={KEY} onmousedown={keepFocus} onclick={() => press("\t")}><kbd class="font-sans">Tab</kbd></Button>
		<Button
			variant={ctrl ? "default" : "outline"}
			class={KEY}
			aria-pressed={ctrl}
			onmousedown={keepFocus}
			onclick={() => (ctrl = !ctrl)}><kbd class="font-sans">Ctrl</kbd></Button
		>
		{#each ARROWS as { arrow, icon: Icon, text } (arrow)}
			<Button variant="outline" class={KEY} aria-label={kitText(text)} onmousedown={keepFocus} onclick={() => pressArrow(arrow)}>
				<Icon aria-hidden="true" />
			</Button>
		{/each}
		<Button variant="outline" class={KEY} onmousedown={keepFocus} onclick={pasteFromClipboard}>{kitText("terminal_paste")}</Button>
	</div>
	<!-- On a phone the hint has nothing to say, but a screen reader still finds the switch. A keyboard in a narrow window shows it. -->
	<div data-slot="terminal-foot" class="text-muted-foreground flex items-center justify-between gap-3 border-t px-2 py-1 text-xs max-sm:not-focus-within:sr-only">
		<p bind:this={hint} id="{uid}-hint" tabindex="-1" class="focus-visible:ring-ring/50 rounded outline-none focus-visible:ring-3">
			{kitText("terminal_leave")}
		</p>
		<Button variant="ghost" size="xs" aria-pressed={screenReader} class="aria-pressed:bg-muted aria-pressed:text-foreground" onclick={() => (screenReader = !screenReader)}>
			{kitText("terminal_screen_reader")}
		</Button>
	</div>
</section>

<PasteDialog
	bind:text={asked}
	refused={clipboardRefused}
	onPaste={sendPaste}
	onClosed={() => void tick().then(() => term?.focus())}
/>
