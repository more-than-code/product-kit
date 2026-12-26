<script lang="ts">
	import { onDestroy } from "svelte";
	import { HumanCheck } from "../human-check/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import type { HumanGate } from "./human-gate.svelte.js";

	/** Where a form shows its card's check. */
	let { gate }: { gate: HumanGate } = $props();

	onDestroy(() => gate.leave());
</script>

<!-- Always there, so a screen reader hears that the form now waits for the person. -->
<p role="status" data-slot="human-status" class="sr-only">{gate.shown ? kitText("human_check") : ""}</p>
{#if gate.shown}
	{#key gate.round}
		<HumanCheck siteKey={gate.siteKey} action={gate.action} onpass={gate.onpass} onfail={gate.onfail} />
	{/key}
{/if}
