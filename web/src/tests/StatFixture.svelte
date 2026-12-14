<script lang="ts">
	import { Stat, StatRow } from "../lib/components/stat/index.js";

	let { columns }: { columns?: 2 | 3 | 4 } = $props();
</script>

<StatRow {columns} aria-label="Totals">
	<Stat label="Sessions" value={1204} />
	<Stat label="Spend" value="$12.40" hint="3 turns unpriced" />
	<Stat label="With no skill loaded">
		<span data-testid="rich">41%</span> of turns
		{#snippet hint()}<span data-testid="rich-hint">88 turns</span>{/snippet}
	</Stat>
</StatRow>
