<script lang="ts">
	import { Input } from "../input/index.js";
	import { Label } from "../label/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { HANDLE_MAX, HANDLE_PATTERN, orgErrorText } from "./org-error.js";

	/**
	 * The name box of an account or organization (`server/handle`): its label, the rule under it, and
	 * the server's refusal in words. The browser checks the form of a name; the server decides the
	 * rest. Put it in the product's form, beside its submit button. Lifted from Skill Forge Cloud's
	 * console.
	 */
	const uid = $props.id();
	let {
		value = $bindable(""),
		name = "name",
		label,
		current,
		gitHub = false,
		verified,
		error,
		disabled = false,
		ref = $bindable(null),
	}: {
		value?: string;
		/** The form field's name. */
		name?: string;
		/** "Name", for another word. */
		label?: string;
		/** The organization's name today: says what a rename means. Leave it out for a first name. */
		current?: string | null;
		/** The product asks GitHub about names: says that an account's name goes only to its owner. */
		gitHub?: boolean;
		/**
		 * For a product with verified organizations: whether this one is verified as `current`. `true` says
		 * that another name has no badge, `false` that a verified organization can still take the name.
		 */
		verified?: boolean;
		/** The refusal: the API's answer, or an error that carries its code. `null` for none. */
		error?: unknown;
		disabled?: boolean;
		ref?: HTMLInputElement | null;
	} = $props();

	const rule = $derived(kitText("org_name_rule", { max: HANDLE_MAX }));
	const rules = $derived([
		rule,
		kitText("org_name_unique"),
		...(gitHub ? [kitText("org_name_github")] : []),
		...(current ? [kitText(verified === false ? "org_name_rename_unverified" : "org_name_rename", { name: current })] : []),
		...(current && verified ? [kitText("org_name_verified", { name: current })] : []),
	]);
</script>

<div data-slot="handle-field" class="flex min-w-0 flex-col gap-1.5">
	<Label for="{uid}-name">{label ?? kitText("org_name")}</Label>
	<Input
		bind:ref
		bind:value
		id="{uid}-name"
		{name}
		{disabled}
		type="text"
		required
		maxlength={HANDLE_MAX}
		pattern={HANDLE_PATTERN}
		title={rule}
		autocomplete="off"
		autocapitalize="none"
		autocorrect="off"
		spellcheck={false}
		class="max-sm:h-11"
		aria-invalid={error ? "true" : undefined}
		aria-describedby={error ? `${uid}-error ${uid}-rule` : `${uid}-rule`}
	/>
	{#if error}
		<p id="{uid}-error" role="alert" data-slot="field-error" class="text-destructive text-sm">{orgErrorText(error)}</p>
	{/if}
	<p id="{uid}-rule" class="text-muted-foreground text-sm">
		{#each rules as text (text)}<span>{text}</span>{" "}{/each}
	</p>
</div>
