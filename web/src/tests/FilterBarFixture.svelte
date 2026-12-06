<script lang="ts">
	import { FilterBar } from "../lib/components/filter-bar/index.js";

	let {
		query = $bindable(""),
		changed = 0,
		active = false,
		onclear,
	}: { query?: string; changed?: number; active?: boolean; onclear?: () => void } = $props();
</script>

{#snippet fields()}
	<label>Project <select id="project"><option>All</option></select></label>
{/snippet}

<FilterBar bind:query searchLabel="Search skills" {fields} {changed} count={3} total={10} {active} {onclear} />
