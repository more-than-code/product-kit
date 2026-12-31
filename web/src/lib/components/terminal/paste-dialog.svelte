<script lang="ts">
	import * as Dialog from "../dialog/index.js";
	import { Button, buttonVariants } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { Textarea } from "../textarea/index.js";
	import { PHONE_DIALOG } from "../../phone-dialog.js";
	import { cn } from "../../utils.js";
	import { cleanPaste } from "./typed-text.js";

	/**
	 * Shows text before it reaches the shell: several lines that a program would run one by one, or an
	 * empty field when the browser does not let the page read the clipboard.
	 */
	let {
		text = $bindable(),
		refused,
		onPaste,
		onClosed,
	}: {
		/** The text to show. The dialog is open while there is one, also an empty one. */
		text: string | undefined;
		refused: boolean;
		onPaste: (text: string) => void;
		onClosed: () => void;
	} = $props();

	function send() {
		const clean = cleanPaste(text ?? "");
		text = undefined;
		if (clean) onPaste(clean);
	}
</script>

<Dialog.Root bind:open={() => text !== undefined, (open) => !open && (text = undefined)}>
	<Dialog.Content
		class={cn("flex flex-col sm:max-w-lg", PHONE_DIALOG)}
		interactOutsideBehavior="ignore"
		onCloseAutoFocus={(event) => {
			event.preventDefault();
			onClosed();
		}}
	>
		<Dialog.Header class="shrink-0 pr-8">
			<Dialog.Title>{kitText(refused ? "terminal_paste_here" : "terminal_paste_title")}</Dialog.Title>
			<Dialog.Description>{kitText(refused ? "terminal_paste_refused" : "terminal_paste_lines")}</Dialog.Description>
		</Dialog.Header>
		<Textarea
			aria-label={kitText("terminal_paste_text")}
			class="min-h-24 flex-1 overflow-auto font-mono whitespace-pre"
			autocapitalize="off"
			autocomplete="off"
			spellcheck={false}
			bind:value={() => text ?? "", (value) => (text = value)}
		/>
		<Dialog.Footer class="shrink-0">
			<Dialog.Close type="button" class={buttonVariants({ variant: "outline" })}>{kitText("cancel")}</Dialog.Close>
			<Button disabled={!text} onclick={send}>{kitText("terminal_paste")}</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
