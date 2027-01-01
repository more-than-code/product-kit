<script lang="ts">
	import type { ComponentProps } from "svelte";
	import { ApprovalEffects, SaveCard } from "../lib/components/approval/index.js";

	type CardProps = Omit<ComponentProps<typeof SaveCard>, "children" | "fields" | "onsave">;
	let {
		title = "Delete records after 30 days",
		who = { scope: "project", owner: "3 projects", note: "Projects", affects: "Everyone who uses them.", role: "Owner of each project", account: "ann@example.com" },
		impact = { severity: "high", kind: "Limit", reason: "Deleted records do not come back", touches: { data: true, secrets: false } },
		changes = [{ key: "days", label: "New value", next: "30 days" }],
		targets = [{ key: "a", name: "Example", now: "no limit", state: "ready" }],
		withFields = false,
		onsave = () => {},
		...rest
	}: Partial<CardProps> & { withFields?: boolean; onsave?: (keys: string[]) => void } = $props();
</script>

{#snippet password()}<input id="password" type="password" required />{/snippet}

<input id="elsewhere" />
<SaveCard {title} {who} {impact} {changes} {targets} {onsave} {...rest} fields={withFields ? password : undefined}>
	<ApprovalEffects effects={[{ key: "deletes", label: "Deletes", headline: "Records older than 30 days" }]} />
</SaveCard>
