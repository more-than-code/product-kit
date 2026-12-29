<script lang="ts" module>
	import type { ChatComposerProps } from "./chat-composer.svelte";
	import type { ChatMessagesProps } from "./chat-messages.svelte";

	export type ChatProps = ChatMessagesProps & ChatComposerProps;
</script>

<script lang="ts">
	import { tick } from "svelte";
	import { phone } from "../../phone.js";
	import { cn } from "../../utils.js";
	import ChatComposer from "./chat-composer.svelte";
	import ChatMessages from "./chat-messages.svelte";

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
		 */
		closeTo?: string;
		class?: string;
	} = $props();
	let chat = $state<HTMLElement | null>(null);

	function onkeydown(event: KeyboardEvent) {
		if (!closeTo || event.key !== "Escape" || event.defaultPrevented || event.isComposing || window.parent === window) return;
		window.parent.postMessage("kit-site-chat:close", closeTo);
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

<svelte:window {onkeydown} />

<div bind:this={chat} data-slot="chat" class={cn("flex h-full min-h-0 min-w-0 flex-col", className)}>
	<ChatMessages {...props} />
	<ChatComposer {...props} />
</div>
