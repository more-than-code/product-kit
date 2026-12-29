<script lang="ts">
	import { onMount } from "svelte";
	import Mic from "@lucide/svelte/icons/mic";
	import Square from "@lucide/svelte/icons/square";
	import { Button, type ButtonSize } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import type { Dictation } from "./dictation.svelte.js";
	import { dictationSupported } from "./speech.js";

	/**
	 * The microphone beside a text field: press, speak, press again. Not there in a browser without
	 * speech recognition. When it goes away, it lets go of the microphone.
	 */
	let {
		dictation,
		label,
		size = "icon-sm",
		disabled = false,
		class: className,
	}: {
		dictation: Dictation;
		/** The field's name, where a form has more than one microphone: "Dictate: Details". */
		label?: string;
		size?: ButtonSize;
		disabled?: boolean;
		class?: string;
	} = $props();

	// Known in the browser only, so the server's page has no button.
	let supported = $state(false);
	onMount(() => {
		supported = dictationSupported();
		const mine = dictation;
		return () => mine.release();
	});
	const name = $derived.by(() => {
		const what = kitText(dictation.active ? "dictation_stop" : "dictation_start");
		return label ? `${what}: ${label}` : what;
	});
</script>

{#if supported}
	<Button
		data-slot="dictation-button"
		variant={dictation.active ? "destructive" : "ghost"}
		{size}
		{disabled}
		aria-label={name}
		title={name}
		class={cn(!dictation.active && "text-muted-foreground", className)}
		onclick={() => dictation.toggle()}
	>
		{#if dictation.active}<Square class="fill-current" />{:else}<Mic />{/if}
	</Button>
{/if}
