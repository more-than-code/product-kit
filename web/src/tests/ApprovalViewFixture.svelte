<script lang="ts">
	import {
		ApprovalClaim,
		ApprovalEffects,
		ApprovalLevel,
		ApprovalMore,
		ApprovalStory,
		ApprovalTouches,
		ApprovalView,
		ApprovalWho,
		type ApprovalEffect,
		type ApprovalImpact,
	} from "../lib/components/approval/index.js";

	/** A decision page with a form of its own; without `wrapped` as one that has not moved to `ApprovalView`. */
	let {
		impact,
		effects,
		owner = "Northwind",
		wrapped = true,
	}: { impact: ApprovalImpact; effects: ApprovalEffect[]; owner?: string; wrapped?: boolean } = $props();
</script>

{#snippet parts()}
	<ApprovalLevel {impact} />
	<ApprovalWho who={{ scope: "organization", owner, affects: "Its members.", role: "Owner of Northwind", account: "ann@example.com" }} />
	<ApprovalTouches {impact} />
	<ApprovalStory story={{ asked: "An agent asked", act: "1 permission", next: "The project can deploy here" }} status="pending" />
	<ApprovalEffects {effects} />
	<ApprovalClaim text="Install test" />
	<ApprovalMore><p id="ends">This link works until 21:02.</p></ApprovalMore>
{/snippet}

{#if wrapped}<ApprovalView {impact}>{@render parts()}</ApprovalView>{:else}{@render parts()}{/if}
<button id="approve">Give access</button>
