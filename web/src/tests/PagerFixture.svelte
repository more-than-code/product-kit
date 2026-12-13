<script lang="ts">
	import { Pager, type PagerRange } from "../lib/components/pager/index.js";

	let {
		count,
		page = $bindable(1),
		pageSize = $bindable(10),
		pageSizes,
		href,
		rangeText,
	}: {
		count: number;
		page?: number;
		pageSize?: number;
		pageSizes?: number[];
		href?: (page: number) => string;
		rangeText?: (range: PagerRange) => string;
	} = $props();
</script>

<Pager {count} {pageSizes} {href} {rangeText} bind:page bind:pageSize previousLabel="Zurück" />
