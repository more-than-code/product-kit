<script lang="ts">
	import type { Snippet } from "svelte";
	import { Checkbox } from "../checkbox/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/** The box a person must tick before an account is made, with the product's words beside it. */
	let {
		checked = $bindable(false),
		missing = $bindable(false),
		error,
		labelId,
		ref = $bindable(null),
		children,
	}: {
		checked?: boolean;
		/** It was needed and not ticked: the box says so until it is. */
		missing?: boolean;
		error?: string;
		labelId: string;
		ref?: HTMLElement | null;
		children: Snippet;
	} = $props();

	const uid = $props.id();
</script>

<div data-slot="agreement" class="flex flex-col gap-1.5">
	<div class="flex items-start gap-3">
		<Checkbox
			bind:ref
			bind:checked
			onCheckedChange={(on) => on && (missing = false)}
			id="{uid}-box"
			required
			class="mt-0.5"
			aria-labelledby={labelId}
			aria-invalid={missing || undefined}
			aria-describedby={missing ? `${uid}-note` : undefined}
		/>
		<!-- On a phone the words carry the 44 px; the margin takes the padding back, so one line leaves no gap. -->
		<label id={labelId} for="{uid}-box" class="text-sm wrap-anywhere max-sm:-my-3 max-sm:py-3">{@render children()}</label>
	</div>
	{#if missing}<p id="{uid}-note" data-slot="field-error" class="text-xs text-destructive">{error ?? kitText("signin_agreement_missing")}</p>{/if}
</div>
