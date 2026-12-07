<script lang="ts">
	import { SheetResize } from "../lib/components/sheet-resize/index.js";

	let {
		width = $bindable(600),
		oncommit,
		onreset,
		max,
		step,
		largeStep,
	}: {
		width?: number;
		oncommit?: (w: number) => void;
		onreset?: () => void;
		max?: number;
		step?: number;
		largeStep?: number;
	} = $props();
</script>

<SheetResize bind:width min={420} {max} {step} {largeStep} {oncommit} {onreset} label="Resize job drawer" />
<output>{width}</output>
