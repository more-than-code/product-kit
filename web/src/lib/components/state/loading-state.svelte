<script lang="ts">
	import LoaderCircle from "@lucide/svelte/icons/loader-circle";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/** A spinner and a label, announced politely (DD's). */
	let { label, class: className }: { label?: string; class?: string } = $props();
</script>

<div data-slot="loading-state" class={cn("text-muted-foreground flex items-center justify-center gap-2 py-8 text-sm", className)} role="status" aria-live="polite">
	<LoaderCircle class="size-4 animate-spin" aria-hidden="true" />
	<span>{label ?? kitText("loading")}</span>
</div>
