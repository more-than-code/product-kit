<script lang="ts">
	// The host card with both of its snippets.
	import type { ComponentProps } from "svelte";
	import { Badge } from "../lib/components/badge/index.js";
	import { HostCard } from "../lib/components/host-card/index.js";

	let props: Omit<ComponentProps<typeof HostCard>, "status" | "children"> = $props();
</script>

<HostCard {...props}>
	{#snippet status()}<Badge variant="outline" tone="success">online</Badge>{/snippet}
	Update the agent to see more.
</HostCard>
