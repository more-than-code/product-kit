<script lang="ts">
	import Building2 from "@lucide/svelte/icons/building-2";
	import { FormDialog } from "../form-dialog/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import AccountForm, { type AccountToOrgProps } from "./account-form.svelte";

	/**
	 * The button and dialog that turn the person's own account into an organization, so that they can
	 * share what is in it: for the account's settings. `ProjectPeople` offers the same by itself.
	 */
	let { label, ...form }: AccountToOrgProps & { /** The button's text. */ label?: string } = $props();

	let open = $state(false);
</script>

<FormDialog bind:open label={label ?? kitText("convert_submit")} icon={Building2} title={kitText("convert_title")} description={kitText("convert_lead")} holdOutside>
	{#snippet children(settle, cancel)}
		<AccountForm {...form} {cancel} ondone={() => settle("success")} />
	{/snippet}
</FormDialog>
