<script lang="ts">
	import * as Sheet from "../lib/components/sheet/index.js";

	let {
		open = $bindable(true),
		onOpenChangeComplete,
	}: { open?: boolean; onOpenChangeComplete?: (open: boolean) => void } = $props();
</script>

<!-- Pins two things products rely on (DD ytho): Root passes other props to bits-ui Dialog.Root,
     and Content renders `after` last, after its close button. -->
<Sheet.Root bind:open {onOpenChangeComplete}>
	<Sheet.Content>
		<Sheet.Title>Image</Sheet.Title>
		<button type="button" data-testid="first">First</button>
		{#snippet after()}
			<div data-testid="after" tabindex="-1">handle</div>
		{/snippet}
	</Sheet.Content>
</Sheet.Root>
