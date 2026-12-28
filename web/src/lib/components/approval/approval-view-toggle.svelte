<script lang="ts">
	import { tick } from "svelte";
	import ChevronDown from "@lucide/svelte/icons/chevron-down";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import type { ApprovalViewState } from "./view.svelte.js";

	/** The row above the buttons that shows everything, or less. */
	let { view }: { view: ApprovalViewState } = $props();

	let row: HTMLButtonElement;

	async function toggle() {
		view.toggle();
		if (!view.compact) return;
		await tick();
		row.scrollIntoView({ block: "nearest" }); // the page got shorter above it
	}
</script>

<!-- `type`: a consent card is a form. -->
<button
	bind:this={row}
	type="button"
	data-slot="approval-view-toggle"
	aria-expanded={!view.compact}
	class="flex min-h-9 w-full items-center justify-between gap-3 rounded-lg border px-3 py-1.5 text-left text-sm font-medium hover:bg-muted/50 focus-visible:outline-2 focus-visible:outline-ring max-sm:min-h-11"
	onclick={toggle}
>
	{kitText(view.compact ? "approval_show_all" : "approval_show_less")}
	<ChevronDown class={cn("size-4 shrink-0", !view.compact && "rotate-180")} aria-hidden="true" />
</button>
