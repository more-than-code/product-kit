<script lang="ts">
	import type { ComponentProps } from "svelte";
	import Languages from "@lucide/svelte/icons/languages";
	import { NativeSelect, NativeSelectOption } from "../native-select/index.js";
	import type { LanguageChoice } from "./i18n.svelte.js";
	import { createLanguagePick } from "./language-pick.svelte.js";
	import { cn } from "../../utils.js";
	import { kitText } from "./kit-text.svelte.js";

	/**
	 * The language choice, for a page header, a Settings row, the sign-in page and a phone's sheet: the
	 * browser's own select with a language icon, each language under its own name. Nothing shows while the
	 * product has one language. A site with one page per language uses `LanguageLinks` instead.
	 * Pass the `createI18n` object. A language that can't be loaded leaves the current one and says so.
	 */
	let {
		i18n,
		label,
		failedLabel,
		class: className,
		...rest
	}: {
		i18n: LanguageChoice;
		/** The select's accessible name. A visible `<label>` can name it instead, by `id`. */
		label?: string;
		failedLabel?: string;
	} & Omit<ComponentProps<typeof NativeSelect>, "value" | "children" | "ref"> = $props();

	const pick = createLanguagePick(() => i18n);
</script>

{#if i18n.locales.length > 1}
	<div data-slot="language-switch" class="flex min-w-0 flex-col items-start gap-1">
		<div class={cn("relative w-fit max-w-full", className)}>
			<NativeSelect
				class="w-full [&>select]:pl-8"
				aria-label={rest["aria-labelledby"] || rest.id ? undefined : (label ?? kitText("language"))}
				aria-busy={pick.busy}
				{...rest}
				bind:value={() => pick.value, pick.choose}
			>
				{#each i18n.locales as { id, label } (id)}
					<NativeSelectOption value={id} lang={id}>{label}</NativeSelectOption>
				{/each}
			</NativeSelect>
			<Languages class="text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2" aria-hidden="true" />
		</div>
		{#if pick.failed}<p role="alert" class="text-destructive text-xs">{failedLabel ?? kitText("language_failed")}</p>{/if}
	</div>
{/if}
