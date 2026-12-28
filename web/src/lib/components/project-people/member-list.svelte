<script lang="ts">
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { RowMenu, type RowMenuItem } from "../row-menu/index.js";
	import { cn } from "../../utils.js";
	import PersonRow from "./person-row.svelte";
	import { personName, roleText, type OrgMember } from "./people.js";

	/**
	 * The people in an organization, with names, pictures and roles, for everyone in it. An email shows
	 * where the answer has one: the server leaves it out for everybody but the organization's owners
	 * and admins (`server/project`). The heading, and the button that invites, are the page's.
	 */
	let {
		members,
		actions,
		label,
		class: className,
	}: {
		members: readonly OrgMember[];
		/** What the person may do to one member, in the row's ⋯ menu; an empty list shows no button. */
		actions?: (member: OrgMember) => RowMenuItem[];
		/** The list's name for a screen reader; "Members" without it. */
		label?: string;
		class?: string;
	} = $props();
</script>

<ul data-slot="member-list" aria-label={label ?? kitText("members")} class={cn("border-border bg-card text-card-foreground divide-border min-w-0 divide-y rounded-lg border", className)}>
	{#each members as member (member.id)}
		{@const items = actions?.(member) ?? []}
		<PersonRow person={member}>
			<span class={member.role === "member" ? "text-muted-foreground" : ""}>{roleText(member.role)}</span>
			{#if items.length}<RowMenu label={kitText("more_actions", { name: personName(member) })} subject={personName(member)} {items} />{/if}
		</PersonRow>
	{/each}
</ul>
