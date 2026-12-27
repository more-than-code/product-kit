<script lang="ts">
	import { Chat, ChatPanel, type ChatCard, type ChatProblem, type ChatProps } from "../lib/components/chat/index.js";

	let { panel = false, open = $bindable(false), ...chat }: ChatProps & { panel?: boolean; open?: boolean } = $props();
</script>

{#snippet host(card: ChatCard)}<p data-testid="host-card" data-latest={card.latest}>{(card.output as { name: string }).name}</p>{/snippet}
{#snippet instead(problem: ChatProblem)}<button type="button">Report instead ({problem.kind})</button>{/snippet}

{#if panel}
	<button type="button" id="opener" onclick={() => (open = true)}>Help</button>
	<ChatPanel bind:open title="Help" {...chat} />
{:else}
	<Chat cards={{ getHost: host }} problemActions={instead} {...chat} />
{/if}
