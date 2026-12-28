<script lang="ts">
	import { Chat, ChatAction, type ChatActions, type ChatCard } from "../lib/components/chat/index.js";

	let { actions }: { actions: ChatActions } = $props();
</script>

{#snippet action(card: ChatCard)}<ChatAction {actions} {card} />{/snippet}

<Chat session={actions.session} cards={{ prepare: action }} />
