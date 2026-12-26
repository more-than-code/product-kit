<script lang="ts">
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { SEVERITY_TONE, TONE_BOX, TONE_TEXT, shownSeverity, type ApprovalImpact } from "./impact.js";

	/**
	 * How serious a decision is, right under its title (README, "Approve pages"): a colour, a shape and a
	 * word together, so the colour never says it alone. `ApprovalCard` and `ConsentCard` draw it from their
	 * `impact`; use it alone on a decision page with a form of its own.
	 */
	let { impact, class: className }: { impact: Pick<ApprovalImpact, "severity" | "kind" | "reason">; class?: string } = $props();

	const severity = $derived(shownSeverity(impact.severity));
	const word = $derived(kitText(`approval_level_${severity}`));
</script>

<div
	data-slot="approval-level"
	data-severity={severity}
	class={cn("flex items-center gap-3 rounded-lg border px-4 py-3", TONE_BOX, SEVERITY_TONE[severity], className)}
>
	<svg viewBox="0 0 24 24" aria-hidden="true" class={cn("size-7 shrink-0", TONE_TEXT)}>
		{#if severity === "low"}
			<circle cx="12" cy="12" r="11" fill="currentColor" />
		{:else if severity === "medium"}
			<path d="M12 .5 23.5 12 12 23.5.5 12Z" fill="currentColor" />
		{:else}
			<path d="M7.4 1h9.2L23 7.4v9.2L16.6 23H7.4L1 16.6V7.4Z" fill="currentColor" />
		{/if}
		<path
			d={{ low: "m7.5 12.5 3 3 6-6.5", medium: "M12 7v5.5M12 16.4v.1", high: "m8.5 8.5 7 7m0-7-7 7" }[severity]}
			class="stroke-card"
			fill="none"
			stroke-width="2.4"
			stroke-linecap="round"
			stroke-linejoin="round"
		/>
	</svg>
	<div class="min-w-0 wrap-anywhere">
		<p class={cn("font-semibold", TONE_TEXT)}>{word}{#if impact.kind}{" · "}{impact.kind}{/if}</p>
		<p class="text-sm text-foreground">{impact.reason}</p>
	</div>
</div>
