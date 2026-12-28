<script lang="ts">
	import type { ComponentProps } from "svelte";
	import { ApprovalCard, ApprovalEffects, ApprovalFields, type ApprovalEffect, type ApprovalField, type Who } from "../lib/components/approval/index.js";

	type CardProps = Omit<ComponentProps<typeof ApprovalCard>, "children" | "after" | "title" | "status" | "statusText" | "unverified" | "who" | "impact">;
	let {
		title = "Claude asks to: Change a report template",
		status = "pending",
		statusText = "Waiting for you to approve it.",
		unverified = false,
		who = { scope: "account", owner: "Your Example account", affects: "Only you.", role: "Yourself", account: "ann@example.com" } as Who,
		impact = { severity: "low", reason: "You can change it back", touches: { data: true } },
		note = $bindable(),
		fields = [{ key: "content", label: "Text", before: "old", after: "new" }],
		diff = false,
		effects,
		...rest
	}: CardProps & Partial<Pick<ComponentProps<typeof ApprovalCard>, "title" | "status" | "statusText" | "unverified" | "who" | "impact">> & {
		fields?: ApprovalField[];
		diff?: boolean;
		effects?: ApprovalEffect[];
	} = $props();
</script>

{#snippet change(field: ApprovalField)}<del>{field.before}</del><ins>{field.after}</ins>{/snippet}

<input id="elsewhere" />
<ApprovalCard {title} {status} {statusText} {unverified} {who} {impact} bind:note {...rest}>
	<ApprovalFields {fields} value={diff ? change : undefined} />
	{#if effects}<ApprovalEffects {effects} />{/if}
	{#snippet after()}<a id="after" href="/library/templates/3">Open it</a>{/snippet}
</ApprovalCard>
<p id="typed">{note}</p>
