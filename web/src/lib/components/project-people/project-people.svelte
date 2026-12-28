<script lang="ts">
	import UserPlus from "@lucide/svelte/icons/user-plus";
	import UsersRound from "@lucide/svelte/icons/users-round";
	import { tick } from "svelte";
	import { Confirm } from "../confirm/index.js";
	import { FormDialog } from "../form-dialog/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import type { RowMenuItem } from "../row-menu/index.js";
	import { cn } from "../../utils.js";
	import AccountForm, { type AccountToOrgProps } from "./account-form.svelte";
	import AddPersonForm from "./add-person-form.svelte";
	import { personName, PROJECT_ROLES, type Person, type ProjectPerson, type ProjectRole, type Visibility } from "./people.js";
	import { projectErrorText } from "./project-error.js";
	import ProjectPersonRow from "./project-person.svelte";

	/**
	 * Who can open a project, and as what (`server/project`): the people, and for those who manage it
	 * the way to add somebody, change a role and remove. Everyone else on the project sees the list and
	 * can leave. In a person's own account, "Add people" turns the account into an organization first,
	 * and then goes on in the same dialog.
	 */
	const uid = $props.id();
	let {
		project,
		org,
		people,
		visibility,
		manages,
		roles = PROJECT_ROLES,
		roleNotes,
		candidates = [],
		inviteLabel,
		account,
		actions,
		onadd,
		oninvite,
		onrole,
		onremove,
		title,
		class: className,
	}: {
		/** The project's name. */
		project: string;
		/** Its organization's name (`orgText`). */
		org: string;
		/**
		 * Everybody with a role of their own on the project, the organization's owners and admins, and
		 * who is marked Outside. Whom only the visibility lets in is one line, from `visibility`.
		 */
		people: readonly ProjectPerson[];
		visibility: Visibility;
		/** The answer of `Access.Manages`: the person may change people and visibility. */
		manages: boolean;
		/** The roles the product uses, from most to least privileged. The last is chosen for somebody new. */
		roles?: readonly ProjectRole[];
		/** What each role may do in this product, for the kit's general words. */
		roleNotes?: Partial<Record<ProjectRole, string>>;
		/** Who is in the organization and has no role of their own here yet. */
		candidates?: readonly Person[];
		/** What `oninvite` takes, for another thing than an email address: "GitHub login". */
		inviteLabel?: string;
		/** The project is in the person's own account: what turns that into an organization. */
		account?: AccountToOrgProps | null;
		/** What else the product offers for one person, in the row's ⋯ menu; an empty list shows no button. */
		actions?: (person: ProjectPerson) => RowMenuItem[];
		/** Each of these throws a refusal: the API's answer, or an error with its fields. */
		onadd: (person: Person, role: ProjectRole) => void | Promise<unknown>;
		/** Invites somebody who is not in the organization. Only for its owners and admins (`Facts.Invite`). */
		oninvite?: (to: string, role: ProjectRole) => void | Promise<unknown>;
		onrole: (person: ProjectPerson, role: ProjectRole) => void | Promise<unknown>;
		/** Takes the person's own role away. For `person.you` it is leaving: go to a page they can open. */
		onremove: (person: ProjectPerson) => void | Promise<unknown>;
		/** The heading; "People" without it. */
		title?: string;
		class?: string;
	} = $props();

	let adding = $state(false);
	const converts = $derived(!!account);

	async function converted() {
		// The product's next answer has no `account`: the dialog stays, to add the first person.
		await tick();
		if (account) adding = false;
	}

	let removing = $state<ProjectPerson | null>(null);
	let asked = $state(false);
	let error = $state<unknown>(null);
	const consequence = $derived.by(() => {
		if (removing?.source === "outside") return kitText("people_end_outside", { project });
		if (removing?.source === "org") return kitText("people_end_org", { org });
		return kitText(visibility === "private" ? "people_end_private" : "people_end_open", { project, org });
	});

	function ask(person: ProjectPerson) {
		removing = person;
		error = null;
		asked = true;
	}
	async function remove() {
		if (!removing) return;
		error = null;
		try {
			await onremove(removing);
			asked = false;
		} catch (e) {
			error = e;
		}
	}
</script>

<section data-slot="project-people" aria-labelledby="{uid}-title" class={cn("min-w-0", className)}>
	<div class="flex min-w-0 flex-wrap items-center justify-between gap-2">
		<h2 id="{uid}-title" tabindex="-1" class="text-foreground px-1 text-sm font-medium outline-none">{title ?? kitText("people")}</h2>
		{#if manages}
			<FormDialog
				bind:open={adding}
				label={kitText("people_add")}
				icon={UserPlus}
				title={converts ? kitText("convert_title") : kitText("people_add_title", { project })}
				description={converts ? kitText("convert_lead") : undefined}
				holdOutside
			>
				{#snippet children(settle, cancel)}
					{#if account}
						<AccountForm {...account} {cancel} ondone={converted} />
					{:else}
						<AddPersonForm {org} {roles} {roleNotes} {candidates} {inviteLabel} {onadd} {oninvite} {cancel} ondone={() => settle("success")} />
					{/if}
				{/snippet}
			</FormDialog>
		{/if}
	</div>
	<ul aria-labelledby="{uid}-title" class="border-border bg-card text-card-foreground divide-border mt-2 min-w-0 divide-y rounded-lg border">
		{#if visibility !== "private"}
			<li data-slot="people-everyone" class="flex min-h-11 min-w-0 items-center gap-3 px-4 py-3 text-sm">
				<span class="bg-muted text-muted-foreground flex size-8 shrink-0 items-center justify-center rounded-full" aria-hidden="true"><UsersRound class="size-4" /></span>
				<span class="min-w-0 wrap-anywhere">{kitText(visibility === "org_view" ? "people_everyone_view" : "people_everyone_work", { org })}</span>
			</li>
		{/if}
		{#each people as person (person.id)}
			<ProjectPersonRow {person} {org} {roles} {manages} actions={actions?.(person) ?? []} onrole={async (role) => onrole(person, role)} onremove={() => ask(person)} />
		{/each}
	</ul>
</section>

<Confirm
	bind:open={asked}
	title={removing?.you ? kitText("people_leave_title", { project }) : kitText("people_remove_title", { name: removing ? personName(removing) : "", project })}
	message={consequence}
	confirmLabel={removing?.you ? kitText("people_leave_confirm") : kitText("people_remove_confirm")}
	onconfirm={remove}
	onCloseAutoFocus={(e) => {
		// The button that opened it goes with the person.
		if (!removing || people.some((p) => p.id === removing?.id)) return;
		e.preventDefault();
		document.getElementById(`${uid}-title`)?.focus();
	}}
>
	{#snippet details()}
		{#if error}<p role="alert" class="text-destructive text-sm break-words">{projectErrorText(error)}</p>{/if}
	{/snippet}
</Confirm>
