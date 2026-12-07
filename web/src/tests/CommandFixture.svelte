<script lang="ts">
	import * as Command from "../lib/components/command/index.js";
</script>

<Command.Root>
	<Command.Input placeholder="Search" />
	<Command.List>
		<Command.Empty>No results.</Command.Empty>
		<Command.Group heading="Pages">
			<Command.Item value="defects">Defects</Command.Item>
			<Command.Item value="settings">Settings</Command.Item>
		</Command.Group>
	</Command.List>
</Command.Root>
