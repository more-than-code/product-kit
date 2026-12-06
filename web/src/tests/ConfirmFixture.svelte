<script lang="ts">
	import { Confirm } from "../lib/components/confirm/index.js";

	let {
		open = $bindable(true),
		onconfirm,
		oncancel,
		focusCancel = false,
	}: { open?: boolean; onconfirm: () => void | Promise<unknown>; oncancel?: () => void; focusCancel?: boolean } = $props();
</script>

<Confirm
	bind:open
	title="Remove acme/web?"
	message="Its usage stays; new sessions stop reporting it."
	confirmLabel="Yes, remove"
	{onconfirm}
	{oncancel}
	{focusCancel}
/>
