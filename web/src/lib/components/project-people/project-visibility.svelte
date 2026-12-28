<script lang="ts">
	import BriefcaseBusiness from "@lucide/svelte/icons/briefcase-business";
	import Eye from "@lucide/svelte/icons/eye";
	import Lock from "@lucide/svelte/icons/lock";
	import { Confirm } from "../confirm/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import * as RadioGroup from "../radio-group/index.js";
	import { cn } from "../../utils.js";
	import { VISIBILITIES, type Visibility } from "./people.js";
	import { projectErrorText } from "./project-error.js";

	/**
	 * Who in its organization can open a project (`server/project`): the choice, for those who manage
	 * the project, and one line for everyone else. A choice says what it changes and asks before it is
	 * saved, since it opens the project to people or takes it from them.
	 */
	const uid = $props.id();
	let {
		value,
		values = VISIBILITIES,
		project,
		org,
		manages,
		account = false,
		notes,
		onchange,
		title,
		class: className,
	}: {
		value: Visibility;
		/** The values the product offers, `private` among them. Without a member role, leave out `org_work`. */
		values?: readonly Visibility[];
		/** The project's name. */
		project: string;
		/** Its organization's name (`orgText`). */
		org: string;
		/** The answer of `Access.Manages`. */
		manages: boolean;
		/** The project is in the person's own account, where nobody else can open it. */
		account?: boolean;
		/** What the product has to add to the question before a choice is saved: that logs open too, say. */
		notes?: Partial<Record<Visibility, string>>;
		/** Saves the choice. A refusal is thrown: the API's answer, or an error with its fields. */
		onchange: (value: Visibility) => void | Promise<unknown>;
		/** The heading; "Who can open it" without it. */
		title?: string;
		class?: string;
	} = $props();

	const icons = { private: Lock, org_view: Eye, org_work: BriefcaseBusiness };
	const choices = $derived(manages && !account ? VISIBILITIES.filter((v) => v === value || values.includes(v)) : [value]);

	let wanted = $state<Visibility>("private");
	let open = $state(false);
	let error = $state<unknown>(null);

	function ask(next: string) {
		if (next === value) return;
		wanted = next as Visibility;
		error = null;
		open = true;
	}
	async function save() {
		error = null;
		try {
			await onchange(wanted);
			open = false;
		} catch (e) {
			error = e;
		}
	}
</script>

{#snippet text(v: Visibility)}
	{@const Icon = icons[v]}
	<Icon class="text-muted-foreground mt-0.5 size-4 shrink-0" aria-hidden="true" />
	<span class="min-w-0 flex-1">
		<span id="{uid}-{v}-name" class="block text-sm wrap-anywhere">{kitText(`visibility_${v}`, { org })}</span>
		<span id="{uid}-{v}-note" class="text-muted-foreground block text-xs wrap-anywhere">{kitText(account ? "visibility_account" : `visibility_${v}_note`, { org })}</span>
	</span>
{/snippet}

<section data-slot="project-visibility" aria-labelledby="{uid}-title" class={cn("min-w-0", className)}>
	<h2 id="{uid}-title" class="text-foreground px-1 text-sm font-medium">{title ?? kitText("visibility")}</h2>
	<div class="border-border bg-card text-card-foreground mt-2 min-w-0 rounded-lg border">
		{#if choices.length > 1}
			<RadioGroup.Root aria-labelledby="{uid}-title" class="divide-border gap-0 divide-y" bind:value={() => value, ask}>
				{#each choices as v (v)}
					<label for="{uid}-{v}" class="flex min-h-11 min-w-0 cursor-pointer items-start gap-3 px-4 py-3">
						<RadioGroup.Item id="{uid}-{v}" value={v} class="mt-0.5" aria-labelledby="{uid}-{v}-name" aria-describedby="{uid}-{v}-note" />
						{@render text(v)}
					</label>
				{/each}
			</RadioGroup.Root>
		{:else}
			<div class="flex min-h-11 min-w-0 items-start gap-3 px-4 py-3">{@render text(value)}</div>
		{/if}
	</div>
</section>

<Confirm
	bind:open
	title={kitText(`visibility_${wanted}_title`, { project, org })}
	message={kitText(`visibility_${wanted}_message`, { project, org })}
	confirmLabel={kitText("visibility_confirm")}
	destructive={false}
	onconfirm={save}
>
	{#snippet details()}
		{#if notes?.[wanted]}<p class="text-sm break-words">{notes[wanted]}</p>{/if}
		{#if error}<p role="alert" class="text-destructive text-sm break-words">{projectErrorText(error)}</p>{/if}
	{/snippet}
</Confirm>
