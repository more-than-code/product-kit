<script lang="ts">
	import * as Sidebar from "../lib/components/sidebar/index.js";

	let {
		showCloseButton = true,
		style,
	}: { showCloseButton?: boolean; style?: string } = $props();
</script>

<Sidebar.Provider {style}>
	<Sidebar.Root menuLabel="Menü" {showCloseButton}>
		<Sidebar.Content>
			<Sidebar.Menu>
				<Sidebar.MenuItem>
					<Sidebar.MenuButton isActive>Chats</Sidebar.MenuButton>
				</Sidebar.MenuItem>
			</Sidebar.Menu>
		</Sidebar.Content>
	</Sidebar.Root>
	<Sidebar.Inset>
		<Sidebar.Trigger />
		<p>Page</p>
	</Sidebar.Inset>
</Sidebar.Provider>
