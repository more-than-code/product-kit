<script lang="ts">
	import { Chat, ChatPanel, type ChatCard, type ChatProblem, type ChatProps } from "../lib/components/chat/index.js";

	let { panel = false, open: opened = false, closeTo, pages, ...chat }: ChatProps & { panel?: boolean; open?: boolean; closeTo?: string; pages?: { href: string; label: string }[] } = $props();
	// Its own state, as a product keeps it: a teardown reads the old value of it.
	// svelte-ignore state_referenced_locally
	let open = $state(opened);
</script>

{#snippet host(card: ChatCard)}<p data-testid="host-card" data-latest={card.latest}>{(card.output as { name: string }).name}</p>{/snippet}
{#snippet instead(problem: ChatProblem)}<button type="button">Report instead ({problem.kind})</button>{/snippet}

{#if panel}
	<button type="button" id="opener" onclick={() => (open = true)}>Help</button>
	<ChatPanel bind:open title="Help" {pages} {...chat} />
{:else}
	<Chat cards={{ getHost: host }} problemActions={instead} {closeTo} {...chat} />
{/if}
