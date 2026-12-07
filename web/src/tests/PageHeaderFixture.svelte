<script lang="ts">
	import { PageHeader } from "../lib/components/page-header/index.js";
</script>

<PageHeader title="Defects" headingId="h" subtitle="Everything open" meta="42 defects">
	{#snippet before()}<nav aria-label="Breadcrumb">Home</nav>{/snippet}
	{#snippet help()}<button type="button" aria-label="About Defects">i</button>{/snippet}
	{#snippet actions()}<button type="button">New defect</button>{/snippet}
	<input aria-label="Search" />
</PageHeader>
