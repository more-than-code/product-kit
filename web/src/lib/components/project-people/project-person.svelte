<script lang="ts">
	import { tick } from "svelte";
	import { Button } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import * as NativeSelect from "../native-select/index.js";
	import { RowMenu, type RowMenuItem } from "../row-menu/index.js";
	import PersonRow from "./person-row.svelte";
	import { personName, roleText, type ProjectPerson, type ProjectRole } from "./people.js";
	import { projectErrorText } from "./project-error.js";

	/** One person of a project's people: their role, and for a manager the change and the removal. */
	let {
		person,
		org,
		roles,
		manages,
		actions,
		onrole,
		onremove,
	}: {
		person: ProjectPerson;
		org: string;
		roles: readonly ProjectRole[];
		manages: boolean;
		actions: RowMenuItem[];
		onrole: (role: ProjectRole) => Promise<unknown>;
		onremove: () => void;
	} = $props();

	const name = $derived(personName(person));
	const outside = $derived(person.source === "outside");
	const given = $derived(outside ? person.role : person.own || null);
	// Your own role is not yours to lower by a slip: another admin changes it, or you leave.
	const changes = $derived(manages && !person.fixedRole && !person.you && !outside && person.source !== "org" && !!person.own);
	const removes = $derived(!!given && !person.fixedRole && (manages || (person.you && !outside)));
	const note = $derived(
		outside ? kitText("people_outside_note", { org }) : person.source === "org" ? kitText("people_from_org", { org }) : person.source === "visibility" ? kitText("people_from_visibility", { role: roleText(person.role), org }) : undefined
	);

	let select = $state<HTMLSelectElement | null>(null);
	let busy = $state(false);
	let error = $state<unknown>(null);

	async function choose(role: string) {
		if (role === person.own) return;
		const held = document.activeElement === select;
		busy = true;
		error = null;
		try {
			await onrole(role as ProjectRole);
		} catch (e) {
			error = e;
		} finally {
			busy = false;
			// What holds is what the product answers, not what was picked.
			if (select) select.value = person.own ?? "";
			// The browser took the focus when the select was disabled.
			await tick();
			if (held && document.activeElement === document.body) select?.focus();
		}
	}
</script>

<PersonRow {person} {outside} {note} error={error ? projectErrorText(error) : undefined}>
	{#if changes}
		<NativeSelect.Root bind:ref={select} aria-label={kitText("people_role_of", { name })} class="w-28" disabled={busy} bind:value={() => person.own as string, choose}>
			{#each roles.includes(person.own as ProjectRole) ? roles : [person.own as ProjectRole, ...roles] as role (role)}
				<NativeSelect.Option value={role}>{roleText(role)}</NativeSelect.Option>
			{/each}
		</NativeSelect.Root>
	{:else}
		<span class={person.role === "admin" ? "" : "text-muted-foreground"}>{person.fixedRole || roleText(person.role)}</span>
	{/if}
	{#if removes}
		<Button variant="ghost" size="sm" disabled={busy} aria-label={person.you ? undefined : kitText("people_remove_name", { name })} onclick={onremove}>
			{person.you ? kitText("people_leave") : kitText("people_remove")}
		</Button>
	{/if}
	{#if actions.length}<RowMenu label={kitText("more_actions", { name })} subject={name} items={actions} />{/if}
</PersonRow>
