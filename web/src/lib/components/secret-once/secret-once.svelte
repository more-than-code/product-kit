<script lang="ts">
	import { Button } from "../button/index.js";
	import { CopyButton } from "../copy-button/index.js";
	import { Input } from "../input/index.js";
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * A secret or link the server shows once (a token, an invite link): a read-only field that
	 * selects on focus, a copy button, a warning and Done. The value lives only in this component;
	 * the product drops it on `ondismiss`. Done is an outline button; `donePrimary` makes it the
	 * page's primary button, for the product to set once the person has copied what it needs
	 * (`oncopy` reports each copy here). Every word is a prop.
	 */
	let {
		id,
		label,
		value,
		note,
		copyLabel,
		copiedLabel,
		failedLabel,
		doneLabel,
		donePrimary = false,
		oncopy,
		ondismiss,
	}: {
		id: string;
		label: string;
		value: string;
		/** The warning, such as "Copy it now: it is not shown again." */
		note: string;
		copyLabel?: string;
		copiedLabel?: string;
		failedLabel?: string;
		doneLabel?: string;
		/** Done as the primary button instead of an outline one. */
		donePrimary?: boolean;
		/** Called after each press of the copy button with whether the copy worked. */
		oncopy?: (copied: boolean) => void;
		ondismiss: () => void;
	} = $props();
</script>

<div data-slot="secret-once" class="flex flex-col gap-2 rounded-lg border p-3">
	<label for={id} class="text-sm font-semibold">{label}</label>
	<div class="flex flex-wrap items-start gap-2">
		<Input {id} readonly class="min-w-0 flex-1 font-mono text-xs" {value} onfocus={(e: FocusEvent) => (e.currentTarget as HTMLInputElement).select()} />
		<CopyButton {value} label={copyLabel ?? kitText("copy")} {copiedLabel} {failedLabel} onResult={oncopy} />
	</div>
	<Notice tone="warning" text={note} />
	<div><Button size="sm" variant={donePrimary ? "default" : "outline"} onclick={ondismiss}>{doneLabel ?? kitText("done")}</Button></div>
</div>
