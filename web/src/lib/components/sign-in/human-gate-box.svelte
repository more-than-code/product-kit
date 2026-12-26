<script lang="ts">
	import { onDestroy } from "svelte";
	import { HumanCheck } from "../human-check/index.js";
	import type { HumanGate } from "./human-gate.svelte.js";

	/** Where a form shows its card's check. */
	let { gate }: { gate: HumanGate } = $props();

	onDestroy(() => gate.leave());
</script>

{#if gate.shown}
	{#key gate.round}
		<HumanCheck siteKey={gate.siteKey} action={gate.action} onpass={gate.onpass} onfail={gate.onfail} />
	{/key}
{/if}
