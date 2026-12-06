<script lang="ts">
	import { urlFilters, type UrlFilters } from "../lib/components/url-filters/index.js";

	let { expose }: { expose: (f: UrlFilters<{ q: string; days: string; sort: string }>) => void } = $props();
	const filters = urlFilters({ q: "", days: "30", sort: "loads:desc" });
	$effect.pre(() => expose(filters));
</script>

<input aria-label="q" bind:value={filters.values.q} />
