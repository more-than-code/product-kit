<script lang="ts">
	import { ClampText } from "../lib/components/clamp-text/index.js";
	import { DataTable, type Column } from "../lib/components/data-table/index.js";

	type Row = { name: string; about: string };
	let { rows, onrowclick, interactive = false }: { rows: Row[]; onrowclick?: (row: Row) => void; interactive?: boolean } = $props();
	const columns: Column<Row>[] = $derived([
		{ key: "name", label: "Skill", value: (r) => r.name },
		{ key: "about", label: "About", value: (r) => r.about, interactive },
	]);
</script>

<DataTable {rows} {columns} rowKey={(r) => r.name} label="Skills" empty="None" {onrowclick}>
	{#snippet cell(row, column)}
		{#if column.key === "about"}<ClampText text={row.about} />{:else}{row.name}{/if}
	{/snippet}
</DataTable>
