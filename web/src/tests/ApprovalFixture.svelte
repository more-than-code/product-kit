<script lang="ts">
	import type { ComponentProps } from "svelte";
	import { ApprovalCard, ApprovalFields, type ApprovalField } from "../lib/components/approval/index.js";

	type CardProps = Omit<ComponentProps<typeof ApprovalCard>, "children" | "after" | "title" | "status" | "statusText" | "unverified">;
	let {
		title = "Claude asks to: Change a CV template",
		status = "pending",
		statusText = "Waiting for you to approve it.",
		unverified = false,
		fields = [{ key: "content", label: "Text", before: "old", after: "new" }],
		diff = false,
		...rest
	}: CardProps & Partial<Pick<ComponentProps<typeof ApprovalCard>, "title" | "status" | "statusText" | "unverified">> & {
		fields?: ApprovalField[];
		diff?: boolean;
	} = $props();
</script>

{#snippet change(field: ApprovalField)}<del>{field.before}</del><ins>{field.after}</ins>{/snippet}

<input id="elsewhere" />
<ApprovalCard {title} {status} {statusText} {unverified} {...rest}>
	<ApprovalFields {fields} value={diff ? change : undefined} />
	{#snippet after()}<a id="after" href="/library/templates/3">Open it</a>{/snippet}
</ApprovalCard>
