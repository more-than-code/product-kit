<script lang="ts">
	import type { Snippet } from "svelte";
	import { cn } from "../../utils.js";
	import ApprovalViewToggle from "./approval-view-toggle.svelte";
	import type { ApprovalImpact } from "./impact.js";
	import { setApprovalView } from "./view.svelte.js";

	/**
	 * The compact view for a decision page with a form of its own (README, "Compact by default"): put the
	 * parts of a waiting decision in it and the fields and buttons right after it. It opens with only what
	 * the person needs to decide, and draws the row that shows everything. `ApprovalCard` and `ConsentCard`
	 * do this by themselves. Leave it out once the decision is made.
	 */
	let {
		impact,
		children,
		class: className,
	}: {
		/** The decision's own `impact`: a high one keeps more in view. */
		impact: Pick<ApprovalImpact, "severity">;
		children: Snippet;
		class?: string;
	} = $props();

	const view = setApprovalView(() => ({ severity: impact.severity, waits: true }));
</script>

<div data-slot="approval-view" data-compact={view.compact} class={cn("flex flex-col", view.compact ? "gap-3" : "gap-4", className)}>
	{@render children()}
	<ApprovalViewToggle {view} />
</div>
