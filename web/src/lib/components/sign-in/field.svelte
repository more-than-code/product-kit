<script lang="ts">
	import Eye from "@lucide/svelte/icons/eye";
	import EyeOff from "@lucide/svelte/icons/eye-off";
	import type { FullAutoFill } from "svelte/elements";
	import { Input } from "../input/index.js";
	import * as InputGroup from "../input-group/index.js";
	import { Label } from "../label/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/** One labelled field with its hint or error under it; a password has a show and hide button. */
	let {
		type,
		name,
		label,
		autocomplete,
		value = $bindable(""),
		shown = $bindable(false),
		hint,
		error,
		maxlength,
		ref = $bindable(null),
	}: {
		type: "text" | "email" | "password";
		name: string;
		label: string;
		autocomplete: FullAutoFill;
		value?: string;
		/** A password is shown as typed. */
		shown?: boolean;
		hint?: string;
		error?: string;
		maxlength?: number;
		ref?: HTMLInputElement | null;
	} = $props();

	const uid = $props.id();
	const id = `${uid}-field`;
	const aria = $derived({
		"aria-invalid": error ? ("true" as const) : undefined,
		"aria-describedby": error || hint ? `${uid}-note` : undefined,
	});
</script>

<div class="flex flex-col gap-1.5">
	<Label for={id}>{label}</Label>
	{#if type === "password"}
		<InputGroup.Root class="max-sm:h-11">
			<InputGroup.Input
				bind:ref
				bind:value
				{id}
				{name}
				type={shown ? "text" : "password"}
				{autocomplete}
				autocapitalize="none"
				autocorrect="off"
				spellcheck={false}
				{...aria}
			/>
			<InputGroup.Addon align="inline-end">
				<InputGroup.Button size="icon-xs" aria-label={kitText("signin_show_password")} aria-pressed={shown} aria-controls={id} onclick={() => (shown = !shown)}>
					{#if shown}<EyeOff />{:else}<Eye />{/if}
				</InputGroup.Button>
			</InputGroup.Addon>
		</InputGroup.Root>
	{:else}
		<Input bind:ref bind:value {id} {name} {type} {autocomplete} {maxlength} class="max-sm:h-11" {...aria} />
	{/if}
	{#if error}
		<p id="{uid}-note" data-slot="field-error" class="text-xs text-destructive">{error}</p>
	{:else if hint}
		<p id="{uid}-note" class="text-xs text-muted-foreground">{hint}</p>
	{/if}
</div>
