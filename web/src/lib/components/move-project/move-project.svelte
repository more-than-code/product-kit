<script lang="ts">
	import ArrowRightLeft from "@lucide/svelte/icons/arrow-right-left";
	import { Button } from "../button/index.js";
	import { Confirm } from "../confirm/index.js";
	import { orgErrorText } from "../handle-field/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import * as NativeSelect from "../native-select/index.js";
	import { orgText, type SwitchOrg } from "../org-switch/org-text.js";
	import { cn } from "../../utils.js";
	import { moveBlockers, type MoveBlockers, type MovePreview, type MoveResult } from "./move.js";

	/**
	 * Moves a project into another organization its owner owns (`server/org`'s `Mover`): the choice of
	 * the organization, and a dialog that says who and what will not follow before the person confirms.
	 * What holds the project shows in the dialog, and nothing has changed then. For the project's
	 * settings, on a page only an owner of its organization sees. Lifted from Defect Drainer's console.
	 */
	const uid = $props.id();
	let {
		name,
		orgs,
		preview,
		move,
		onmoved,
		blockerText,
		note,
		disabled = false,
		class: className,
	}: {
		/** The project's name. */
		name: string;
		/** The other organizations the person owns, without the project's own. */
		orgs: readonly SwitchOrg[];
		/** Asks the API what the move would do. A refusal is thrown. */
		preview: (orgId: string) => Promise<MovePreview>;
		/** Moves the project. A refusal is thrown: the API's answer, or an error with its fields. */
		move: (orgId: string) => Promise<MoveResult | void>;
		/** The project has moved: go to it in the other organization, and show `result.warnings`. */
		onmoved?: (orgId: string, result: MoveResult) => void | Promise<unknown>;
		/** One line for what holds the project, by the server's name for it: "2 running jobs". */
		blockerText: (kind: string, count: number) => string;
		/** What the product has to add: what follows the project, what has to reconnect. */
		note?: string;
		disabled?: boolean;
		class?: string;
	} = $props();

	let chosen = $state("");
	const target = $derived(orgs.find((o) => o.id === chosen));
	const org = $derived(target ? orgText(target) : "");

	let open = $state(false);
	let seen = $state<MovePreview | null>(null);
	/** What the move itself was refused for: newer than the preview's. */
	let refused = $state<MoveBlockers | null>(null);
	let error = $state<unknown>(null);
	const holds = $derived(refused ?? seen);
	const kinds = $derived(Object.entries(holds?.blockers ?? {}).filter(([, count]) => count > 0));
	const blocked = $derived(kinds.length > 0 || holds?.name_taken === true);

	let asked = 0;
	async function ask() {
		if (!target) return;
		const ticket = ++asked;
		seen = refused = error = null;
		open = true;
		try {
			const answer = await preview(target.id);
			if (ticket === asked) seen = answer;
		} catch (e) {
			if (ticket === asked) error = e;
		}
	}

	async function confirm() {
		if (!target) return;
		const { id } = target;
		error = null;
		let result: MoveResult | void;
		try {
			result = await move(id);
		} catch (e) {
			refused = moveBlockers(e);
			if (!refused) error = e;
			return;
		}
		open = false;
		await onmoved?.(id, result ?? {});
	}
</script>

<div data-slot="move-project" class={cn("flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center", className)}>
	{#if orgs.length}
		<label for="{uid}-org" class="sr-only">{kitText("move_to")}</label>
		<NativeSelect.Root id="{uid}-org" class="w-full sm:w-56" {disabled} bind:value={chosen}>
			<NativeSelect.Option value="">{kitText("move_choose")}</NativeSelect.Option>
			{#each orgs as o (o.id)}
				<NativeSelect.Option value={o.id}>{orgText(o)}</NativeSelect.Option>
			{/each}
		</NativeSelect.Root>
		<Button variant="outline" disabled={disabled || !target} onclick={ask}>
			<ArrowRightLeft data-icon="inline-start" />{kitText("move_project")}
		</Button>
	{:else}
		<p class="text-muted-foreground text-sm">{kitText("move_none")}</p>
	{/if}
</div>

<Confirm
	bind:open
	title={kitText("move_title", { name, org })}
	message={kitText("move_message", { org })}
	confirmLabel={kitText("move_confirm")}
	destructive={false}
	confirmDisabled={!seen || blocked}
	onconfirm={confirm}
>
	{#snippet details()}
		<div class="flex flex-col gap-2 text-sm break-words">
			{#if note}<p class="text-muted-foreground">{note}</p>{/if}
			{#if blocked}
				<div role="alert" data-slot="move-blocked" class="text-destructive">
					<p>{kitText("move_error_blocked")}</p>
					<ul class="list-disc ps-5">
						{#each kinds as [kind, count] (kind)}<li>{blockerText(kind, count)}</li>{/each}
						{#if holds?.name_taken}<li>{kitText("move_name_taken", { org })}</li>{/if}
					</ul>
				</div>
			{:else if seen}
				<div role="status" data-slot="move-leaving">
					{#if seen.people}<p>{kitText("move_people", { count: seen.people })}</p>{:else}<p>{kitText("move_nobody")}</p>{/if}
					{#if seen.invites}<p>{kitText("move_invites", { count: seen.invites })}</p>{/if}
				</div>
			{:else if !error}
				<p role="status" class="text-muted-foreground">{kitText("move_checking")}</p>
			{/if}
			{#if error}<p role="alert" class="text-destructive">{orgErrorText(error)}</p>{/if}
		</div>
	{/snippet}
</Confirm>
