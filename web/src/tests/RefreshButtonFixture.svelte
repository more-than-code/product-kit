<script lang="ts">
	import { PageHeader } from "../lib/components/page-header/index.js";
	import { RefreshButton } from "../lib/components/refresh-button/index.js";

	let { onrefresh, ...labels }: { onrefresh: () => unknown; [label: string]: unknown } = $props();
	let typed = $state("");
</script>

<PageHeader title="A project">
	{#snippet actions()}<RefreshButton {onrefresh} {...labels} />{/snippet}
</PageHeader>
<input aria-label="Note" bind:value={typed} />
