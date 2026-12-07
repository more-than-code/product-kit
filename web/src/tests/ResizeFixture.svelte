<script lang="ts">
	import { SheetResize } from "../lib/components/sheet-resize/index.js";

	let { width = $bindable(600), oncommit, max }: { width?: number; oncommit?: (w: number) => void; max?: number } = $props();
</script>

<SheetResize bind:width min={420} {max} {oncommit} label="Resize job drawer" />
<output>{width}</output>
