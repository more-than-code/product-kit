<script lang="ts">
	import { RecordHeader, RecordLabel } from "../lib/components/record-header/index.js";
	import { Button } from "../lib/components/button/index.js";

	let {
		full = true,
		level,
		headingId,
		onlyActions = false,
	}: { full?: boolean; level?: 1 | 2; headingId?: string; onlyActions?: boolean } = $props();
</script>

{#if full}
	<RecordHeader title="Senior Platform Engineer report" recordId="report 305" labelsLabel="About this report" {level} {headingId}>
		{#snippet before()}<nav data-testid="crumbs">Reports</nav>{/snippet}
		{#snippet context()}for <a href="/projects/1">Acme · Platform Engineer</a>{/snippet}
		{#snippet labels()}
			<RecordLabel label="82 / 100" tone="success" name="Review: 82 out of 100">
				{#snippet popover()}<p data-testid="breakdown">Match 88</p>{/snippet}
			</RecordLabel>
			<RecordLabel label="2 pages">
				{#snippet after()}<button type="button" data-testid="shorten">Shorten</button>{/snippet}
			</RecordLabel>
			<RecordLabel href="/templates/classic" variant="outline" title="Open the template">Template: Classic</RecordLabel>
		{/snippet}
		{#snippet details()}Created 12 Dec · Updated 19 Dec{/snippet}
		{#snippet controls()}<Button variant="outline" data-testid="view">Rendered</Button>{/snippet}
		{#snippet actions()}<Button data-testid="edit">Edit text</Button>{/snippet}
	</RecordHeader>
{:else if onlyActions}
	<RecordHeader title="Login button does nothing">
		{#snippet actions()}<Button>Verify</Button>{/snippet}
	</RecordHeader>
{:else}
	<RecordHeader title="Bare record" />
{/if}
