<script lang="ts">
	import { BottomSheet } from "../lib/components/bottom-sheet/index.js";

	let { open = $bindable(true) }: { open?: boolean } = $props();
</script>

<BottomSheet bind:open title="Sort">
	<button type="button">Name</button>
</BottomSheet>
