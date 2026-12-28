<script lang="ts" module>
	/** What turning the person's own account into an organization needs (`server/org`'s `Converter`). */
	export type AccountToOrgProps = {
		/** The account's name today, empty for none: the organization may keep it. */
		name?: string | null;
		/** Turns the account into an organization with this name. A refusal is thrown. */
		onconvert: (name: string) => void | Promise<unknown>;
		/** What the product has to add: what else belongs to the account and stays with it. */
		note?: string;
		/** As `HandleField`'s. */
		gitHub?: boolean;
		verified?: boolean;
	};
</script>

<script lang="ts">
	import { untrack, type Snippet } from "svelte";
	import { Button } from "../button/index.js";
	import { HandleField } from "../handle-field/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	let { name, onconvert, note, gitHub, verified, ondone, cancel }: AccountToOrgProps & { ondone: () => void; cancel: Snippet } = $props();

	let value = $state(untrack(() => name ?? ""));
	let busy = $state(false);
	let error = $state<unknown>(null);

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		busy = true;
		error = null;
		try {
			await onconvert(value.trim());
			ondone();
		} catch (e) {
			error = e;
		} finally {
			busy = false;
		}
	}
</script>

<form data-slot="account-to-org" class="flex min-w-0 flex-col gap-4" onsubmit={submit}>
	<ul class="flex list-disc flex-col gap-1 ps-5 text-sm break-words">
		<li>{kitText("convert_stays")}</li>
		<li>{kitText("convert_owner")}</li>
		<li>{kitText("convert_new_account")}</li>
		{#if note}<li>{note}</li>{/if}
		<li class="font-medium">{kitText("convert_final")}</li>
	</ul>
	<HandleField bind:value label={kitText("convert_name")} current={name} {gitHub} {verified} {error} disabled={busy} />
	<div class="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
		{@render cancel()}
		<Button type="submit" disabled={busy}>{kitText("convert_submit")}</Button>
	</div>
</form>
