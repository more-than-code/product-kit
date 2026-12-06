<script lang="ts">
	import * as Table from "../lib/components/table/index.js";

	let { stackLabels = false, rows = ["a"] }: { stackLabels?: boolean; rows?: string[] } = $props();
</script>

<Table.Root {stackLabels}>
	<Table.Header>
		<Table.Row>
			<Table.Head>Name</Table.Head>
			<Table.Head>Status</Table.Head>
			<Table.Head><span class="sr-only">Actions</span></Table.Head>
		</Table.Row>
	</Table.Header>
	<Table.Body>
		{#each rows as row (row)}
			<Table.Row>
				<Table.Cell>{row}</Table.Cell>
				<Table.Cell>ok</Table.Cell>
				<Table.Cell>menu</Table.Cell>
			</Table.Row>
		{/each}
		<Table.Row>
			<Table.Cell colspan={3}>footer note</Table.Cell>
		</Table.Row>
	</Table.Body>
</Table.Root>
