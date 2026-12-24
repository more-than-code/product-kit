<script lang="ts">
	import * as NativeSelect from "../lib/components/native-select/index.js";

	let { value = $bindable("b"), disabled = false, size = "default" as "default" | "sm", selectClass = undefined as string | undefined } = $props();
	const options = [
		{ value: "a", label: "Alpha" },
		{ value: "b", label: "Beta" },
	];
</script>

<label for="pick">Pick</label>
<NativeSelect.Root id="pick" name="pick" bind:value {disabled} {size} {selectClass} class="w-full" required>
	{#each options as o (o.value)}
		<NativeSelect.Option value={o.value}>{o.label}</NativeSelect.Option>
	{/each}
	<NativeSelect.OptGroup label="More">
		<NativeSelect.Option value="c">Gamma</NativeSelect.Option>
	</NativeSelect.OptGroup>
</NativeSelect.Root>
<output data-testid="value">{value}</output>
