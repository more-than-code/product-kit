<script lang="ts">
	import { untrack, type Snippet } from "svelte";
	import { Button } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { Input } from "../input/index.js";
	import { Label } from "../label/index.js";
	import * as NativeSelect from "../native-select/index.js";
	import { personName, roleText, type Person, type ProjectRole } from "./people.js";
	import { projectErrorText } from "./project-error.js";

	/** The form of "Add people": somebody in the organization, or somebody new, and their role. */
	const uid = $props.id();
	const NEW = "new";
	let {
		org,
		roles,
		roleNotes,
		candidates,
		inviteLabel,
		onadd,
		oninvite,
		ondone,
		cancel,
	}: {
		org: string;
		roles: readonly ProjectRole[];
		roleNotes?: Partial<Record<ProjectRole, string>>;
		candidates: readonly Person[];
		inviteLabel?: string;
		onadd: (person: Person, role: ProjectRole) => void | Promise<unknown>;
		oninvite?: (to: string, role: ProjectRole) => void | Promise<unknown>;
		ondone: () => void;
		cancel: Snippet;
	} = $props();

	// "p:" keeps a person's id apart from the choice of somebody new.
	let chosen = $state(untrack(() => (candidates.length === 0 && oninvite ? NEW : "")));
	let to = $state("");
	let role = $state<ProjectRole>(untrack(() => roles[roles.length - 1]));
	let busy = $state(false);
	let error = $state<unknown>(null);
	const roleNote = $derived(roleNotes?.[role] ?? kitText(`role_${role}_note`));

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		const person = candidates.find((p) => `p:${p.id}` === chosen);
		busy = true;
		error = null;
		try {
			if (chosen === NEW) await oninvite?.(to.trim(), role);
			else if (person) await onadd(person, role);
			else return;
			ondone();
		} catch (e) {
			error = e;
		} finally {
			busy = false;
		}
	}
</script>

{#if candidates.length === 0 && !oninvite}
	<div class="flex flex-col gap-4 text-sm">
		<p>{kitText("people_all_added", { org })} {kitText("people_ask", { org })}</p>
		<div class="flex flex-col sm:flex-row sm:justify-end">{@render cancel()}</div>
	</div>
{:else}
	<form data-slot="add-person" class="flex min-w-0 flex-col gap-4" onsubmit={submit}>
		{#if candidates.length}
			<div class="flex min-w-0 flex-col gap-1.5">
				<Label for="{uid}-person">{kitText("people_person")}</Label>
				<NativeSelect.Root id="{uid}-person" class="w-full" required disabled={busy} bind:value={chosen} aria-describedby={oninvite ? undefined : `${uid}-ask`}>
					<NativeSelect.Option value="">{kitText("people_choose")}</NativeSelect.Option>
					{#if oninvite}<NativeSelect.Option value={NEW}>{kitText("people_new", { org })}</NativeSelect.Option>{/if}
					{#each candidates as person (person.id)}
						<NativeSelect.Option value="p:{person.id}">{personName(person)}{person.name && person.email ? ` (${person.email})` : ""}</NativeSelect.Option>
					{/each}
				</NativeSelect.Root>
				{#if !oninvite}<p id="{uid}-ask" class="text-muted-foreground text-sm">{kitText("people_ask", { org })}</p>{/if}
			</div>
		{/if}
		{#if chosen === NEW}
			<div class="flex min-w-0 flex-col gap-1.5">
				<Label for="{uid}-to">{inviteLabel ?? kitText("people_email")}</Label>
				<Input id="{uid}-to" type={inviteLabel ? "text" : "email"} required disabled={busy} autocomplete="off" autocapitalize="none" spellcheck={false} class="max-sm:h-11" bind:value={to} aria-describedby="{uid}-joins" />
				<p id="{uid}-joins" class="text-muted-foreground text-sm">{kitText("people_joins", { org })}</p>
			</div>
		{/if}
		<div class="flex min-w-0 flex-col gap-1.5">
			<Label for="{uid}-role">{kitText("people_role")}</Label>
			<NativeSelect.Root id="{uid}-role" class="w-full" disabled={busy} bind:value={role} aria-describedby="{uid}-can">
				{#each roles as r (r)}<NativeSelect.Option value={r}>{roleText(r)}</NativeSelect.Option>{/each}
			</NativeSelect.Root>
			<p id="{uid}-can" class="text-muted-foreground text-sm">{roleNote}</p>
		</div>
		{#if error}<p role="alert" class="text-destructive text-sm break-words">{projectErrorText(error)}</p>{/if}
		<div class="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
			{@render cancel()}
			<Button type="submit" disabled={busy}>{chosen === NEW ? kitText("people_invite") : kitText("people_add_submit")}</Button>
		</div>
	</form>
{/if}
