<script lang="ts">
	import { FormDialog } from "../lib/components/form-dialog/index.js";

	let {
		open = $bindable(false),
		result = "success",
		failed = false,
		holdOutside = false,
		id,
		onCloseComplete,
	}: { open?: boolean; result?: string; failed?: boolean; holdOutside?: boolean; id?: string; onCloseComplete?: () => void } = $props();
</script>

<FormDialog
	bind:open
	{id}
	label="Add member"
	title="Add a member"
	description="They need an account first."
	{failed}
	{holdOutside}
	{onCloseComplete}
>
	{#snippet children(settle, cancel)}
		<form
			onsubmit={(e) => {
				e.preventDefault();
				settle(result);
			}}
		>
			<input aria-label="Email" />
			<button type="submit">Add</button>
			{@render cancel()}
		</form>
	{/snippet}
</FormDialog>
