<script lang="ts">
	import type { ComponentProps } from "svelte";
	import { NativeSelect, NativeSelectOption } from "../native-select/index.js";
	import type { LanguageChoice } from "./i18n.svelte.js";
	import { kitText } from "./kit-text.svelte.js";

	/**
	 * The language choice, for the account menu, a Settings row and the sign-in page: the browser's
	 * own select, each language under its own name. Nothing shows while the product has one language.
	 * Pass the `createI18n` object. A language that can't be loaded leaves the current one and says so.
	 */
	let {
		i18n,
		label,
		failedLabel,
		...rest
	}: {
		i18n: LanguageChoice;
		/** The select's accessible name. A visible `<label>` can name it instead, by `id`. */
		label?: string;
		failedLabel?: string;
	} & Omit<ComponentProps<typeof NativeSelect>, "value" | "children" | "ref"> = $props();

	/** The language being loaded. The select shows it meanwhile, and goes back if it fails. */
	let pending = $state<string | null>(null);
	let failed = $state(false);

	async function choose(id: string) {
		pending = id;
		failed = false;
		try {
			await i18n.setLocale(id);
		} catch {
			if (pending === id) failed = true;
		}
		if (pending === id) pending = null;
	}
</script>

{#if i18n.locales.length > 1}
	<div data-slot="language-switch" class="flex min-w-0 flex-col items-start gap-1">
		<NativeSelect
			aria-label={rest["aria-labelledby"] || rest.id ? undefined : (label ?? kitText("language"))}
			aria-busy={pending !== null}
			{...rest}
			bind:value={() => pending ?? i18n.locale, choose}
		>
			{#each i18n.locales as { id, label } (id)}
				<NativeSelectOption value={id} lang={id}>{label}</NativeSelectOption>
			{/each}
		</NativeSelect>
		{#if failed}<p role="alert" class="text-destructive text-xs">{failedLabel ?? kitText("language_failed")}</p>{/if}
	</div>
{/if}
