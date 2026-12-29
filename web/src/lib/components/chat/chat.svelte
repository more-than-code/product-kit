<script lang="ts" module>
	import type { ChatComposerProps } from "./chat-composer.svelte";
	import type { ChatMessagesProps } from "./chat-messages.svelte";

	export type ChatProps = ChatMessagesProps & ChatComposerProps;
</script>

<script lang="ts">
	import { tick } from "svelte";
	import { phone } from "../../phone.js";
	import { cn } from "../../utils.js";
	import { releaseMicrophone } from "../dictation/speech.js";
	import ChatComposer from "./chat-composer.svelte";
	import ChatMessages from "./chat-messages.svelte";
	import { plainPress } from "./links.js";

	/**
	 * A whole chat: the conversation over the box. It fills its container, which must have a height,
	 * and lays itself out by the container's width, so it fits a page, a side panel or a phone.
	 */
	let {
		closeTo,
		class: className,
		...props
	}: ChatProps & {
		/**
		 * Only for a page that a landing site shows in its `SiteChat` frame: the site's origin, such as
		 * `https://example.com`. Escape then tells that site to close the panel; the key itself stays in the frame.
		 * A link to a page of the site changes the site's page, and `dictation` waits until the site has said
		 * that it tells the chat when the panel closes: a frame can't see that.
		 */
		closeTo?: string;
		class?: string;
	} = $props();
	let chat = $state<HTMLElement | null>(null);
	/** The site around the frame runs `SiteChat`'s script. */
	let siteAnswers = $state(false);

	/** Not known while a server renders the page, nor in the first render in the browser, which has to match it. */
	let framed = $state<boolean>();
	const dictation = $derived(closeTo !== undefined && framed !== false && !siteAnswers ? false : props.dictation);
	const tellSite = (word: unknown) => window.parent.postMessage(word, closeTo!);

	$effect(() => {
		const inFrame = closeTo !== undefined && window.parent !== window;
		framed = inFrame;
		if (inFrame) tellSite("kit-site-chat:hello");
	});

	function onmessage(event: MessageEvent) {
		if (!framed || event.source !== window.parent || event.origin !== new URL(closeTo!).origin) return;
		if (event.data === "kit-site-chat:here") {
			// A script that loaded after the panel was opened has missed the first hello.
			if (!siteAnswers) tellSite("kit-site-chat:hello");
			siteAnswers = true;
		} else if (event.data === "kit-site-chat:closed") releaseMicrophone();
	}

	function onkeydown(event: KeyboardEvent) {
		if (!framed || event.key !== "Escape" || event.defaultPrevented || event.isComposing) return;
		tellSite("kit-site-chat:close");
	}

	/** Without the site's script the link opens in a new tab, as any other. */
	function onclick(event: MouseEvent) {
		if (!siteAnswers || event.defaultPrevented) return;
		const link = plainPress(event);
		if (link?.origin !== new URL(closeTo!).origin) return;
		event.preventDefault();
		tellSite({ type: "kit-site-chat:go", href: link.href });
	}

	/**
	 * A pressed starter, Send, Stop or Try again goes away or is locked, and the focus would fall out of
	 * the chat with it. It goes to the box instead, or to the conversation where the box is locked or
	 * would bring up a phone's keyboard.
	 */
	$effect.pre(() => {
		void [props.session.messages, props.session.busy, props.session.problem, props.session.restingUntil, props.session.keep];
		const held = document.activeElement;
		if (!held || !chat?.contains(held)) return;
		void tick().then(() => {
			const now = document.activeElement;
			if ((held.isConnected && !held.matches(":disabled")) || (now && now !== held && now !== document.body)) return;
			const box = phone.current ? null : chat?.querySelector<HTMLElement>('[data-slot="chat-box"]:not(:disabled)');
			(box ?? chat?.querySelector<HTMLElement>('[role="log"]'))?.focus();
		});
	});
</script>

<svelte:window {onkeydown} {onclick} {onmessage} />

<div bind:this={chat} data-slot="chat" class={cn("flex h-full min-h-0 min-w-0 flex-col", className)}>
	<ChatMessages {...props} />
	<ChatComposer {...props} {dictation} />
</div>
