<script lang="ts">
	import { ConsentCard, ConsentScopes, type ConsentScope } from "../lib/components/consent/index.js";
	import type { ApprovalImpact, Story, Who } from "../lib/components/approval/index.js";

	let {
		unverified = false,
		who = { scope: "organization", owner: "Example", affects: "Its members.", role: "Owner of Example", account: "ann@example.com" },
		impact = { severity: "medium", reason: "Lets an app in", touches: { access: true } },
		story,
		problem,
		error,
		busy = $bindable(false),
		onallow,
		ondeny,
		allowAction,
		denyAction,
		items = [],
		ticked = $bindable([]),
		name,
	}: {
		unverified?: boolean;
		who?: Who;
		impact?: ApprovalImpact;
		story?: Story;
		problem?: string;
		error?: string;
		busy?: boolean;
		onallow?: () => void;
		ondeny?: () => void;
		allowAction?: string;
		denyAction?: string;
		items?: ConsentScope[];
		ticked?: string[];
		name?: string;
	} = $props();
</script>

<ConsentCard
	title="Connect Claude"
	headingId="consent-title"
	{unverified}
	returnsTo="https://claude.ai/api/mcp/auth_callback"
	{who}
	{impact}
	{story}
	{problem}
	{error}
	bind:busy
	{onallow}
	{ondeny}
	{allowAction}
	{denyAction}
>
	{#snippet lead()}<span id="lead">Claude wants to work in Example.</span>{/snippet}
	<ConsentScopes legend="It will be able to" {items} {name} bind:value={ticked}>Nothing is resolved on its word.</ConsentScopes>
	<input id="field" name="note" />
</ConsentCard>
<p id="ticked">{ticked.join(",")}</p>
