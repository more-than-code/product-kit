<script lang="ts">
	import { HelpTip } from "../lib/components/help-tip/index.js";
	import * as Table from "../lib/components/table/index.js";

	let { stackLabels = false, rows = ["a"], tips = false }: { stackLabels?: boolean; rows?: string[]; tips?: boolean } = $props();
</script>

<Table.Root {stackLabels}>
	<Table.Header>
		<Table.Row>
			<Table.Head>Name</Table.Head>
			<Table.Head>Status {#if tips}<HelpTip label="About Status" text="Whether it runs." />{/if}</Table.Head>
			<Table.Head><span class="sr-only">Actions</span> {#if tips}<HelpTip label="About Actions" text="What you can do." />{/if}</Table.Head>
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
