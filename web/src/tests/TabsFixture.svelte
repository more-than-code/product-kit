<script lang="ts">
	import * as Tabs from "../lib/components/tabs/index.js";

	let { orientation = "horizontal" }: { orientation?: "horizontal" | "vertical" } = $props();
</script>

<Tabs.Root value="a" {orientation}>
	<Tabs.List>
		<Tabs.Trigger value="a">A</Tabs.Trigger>
		<Tabs.Trigger value="b">B</Tabs.Trigger>
	</Tabs.List>
	<Tabs.Content value="a">Panel A</Tabs.Content>
	<Tabs.Content value="b">Panel B</Tabs.Content>
</Tabs.Root>
