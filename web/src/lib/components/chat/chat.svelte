<script lang="ts" module>
	import type { ChatComposerProps } from "./chat-composer.svelte";
	import type { ChatMessagesProps } from "./chat-messages.svelte";

	export type ChatProps = ChatMessagesProps & ChatComposerProps;
</script>

<script lang="ts">
	import { cn } from "../../utils.js";
	import ChatComposer from "./chat-composer.svelte";
	import ChatMessages from "./chat-messages.svelte";

	/**
	 * A whole chat: the conversation over the box. It fills its container, which must have a height,
	 * and lays itself out by the container's width, so it fits a page, a side panel or a phone.
	 */
	let { class: className, ...props }: ChatProps & { class?: string } = $props();
</script>

<div data-slot="chat" class={cn("flex h-full min-h-0 min-w-0 flex-col", className)}>
	<ChatMessages {...props} />
	<ChatComposer {...props} />
</div>
