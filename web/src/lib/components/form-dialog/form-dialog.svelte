<script lang="ts">
	import Plus from "@lucide/svelte/icons/plus";
	import { untrack, type Component, type Snippet } from "svelte";
	import * as Dialog from "../dialog/index.js";
	import { buttonVariants, type ButtonVariant } from "../button/index.js";
	import { PHONE_DIALOG } from "../../phone-dialog.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * A button that opens a dialog holding one form: the place for "Add member" or "Create project",
	 * in a `PageHeader`'s `actions` or a card's `Card.Action`, never under the list (README, "Page
	 * layout"). A success closes it, a failure keeps it open with what was typed, and closing returns
	 * focus to the button. The form unmounts on close, so anything it holds (a pasted secret) is
	 * dropped. It is never taller than the screen: the form scrolls under the title. Below 640 px it
	 * is a sheet at the bottom of the screen, as `Confirm` is. `Confirm` stays for yes-or-no questions.
	 * Lifted from Deploybot's console.
	 */
	const uid = $props.id();
	let {
		open = $bindable(false),
		id = `${uid}-trigger`,
		label,
		icon: Icon = Plus,
		variant = "outline",
		title,
		description,
		failed = false,
		holdOutside = false,
		cancelLabel,
		onCloseComplete,
		children,
	}: {
		open?: boolean;
		/** The button's id. */
		id?: string;
		/** The button's text. */
		label: string;
		/** The button's icon; `null` for none. */
		icon?: Component<{ class?: string }> | null;
		/** The button's look: `default` when it is the page's primary action. */
		variant?: ButtonVariant;
		title: string;
		description?: string;
		/** The page's last action, this form's, failed: a new failure opens the dialog. */
		failed?: boolean;
		/** Ignore taps outside, so a stray one does not drop what was typed. */
		holdOutside?: boolean;
		cancelLabel?: string;
		/** Runs once the dialog is gone, e.g. to show a toast outside it. */
		onCloseComplete?: () => void;
		/**
		 * The form. Call `settle` with how it went: a SvelteKit action result's `type`, or "success" or
		 * "failure". Render `cancel` beside the submit button.
		 */
		children: Snippet<[settle: (result: string) => void, cancel: Snippet]>;
	} = $props();

	// A failure opens the dialog once: dismissed, it stays closed until the next one.
	let sawFailure = false;
	$effect.pre(() => {
		if (failed && !sawFailure) untrack(() => (open = true));
		sawFailure = failed;
	});

	function settle(result: string) {
		if (result === "success" || result === "redirect") open = false;
		else if (result === "failure" || result === "error") open = true;
	}
</script>

{#snippet cancel()}
	<Dialog.Close type="button" class={buttonVariants({ variant: "outline" })}>{cancelLabel ?? kitText("cancel")}</Dialog.Close>
{/snippet}

<Dialog.Root
	bind:open
	onOpenChangeComplete={(isOpen) => {
		if (!isOpen) onCloseComplete?.();
	}}
>
	<Dialog.Trigger {id} class={buttonVariants({ variant })}>
		{#if Icon}<Icon class="size-4" />{/if}
		{label}
	</Dialog.Trigger>
	<Dialog.Content
		class={cn("flex flex-col sm:max-w-md", PHONE_DIALOG)}
		interactOutsideBehavior={holdOutside ? "ignore" : "close"}
		onCloseAutoFocus={(e) => {
			// bits-ui returns focus to what had it on opening; Safari never focuses a clicked button.
			e.preventDefault();
			document.getElementById(id)?.focus();
		}}
	>
		<Dialog.Header class="shrink-0 pr-8">
			<Dialog.Title class="break-words">{title}</Dialog.Title>
			{#if description}
				<Dialog.Description class="break-words">{description}</Dialog.Description>
			{/if}
		</Dialog.Header>
		<!-- Out to the dialog's edges and back in, so a field's focus ring is not cut off. -->
		<div data-slot="form-dialog-body" class="-mx-4 -my-1 min-h-0 overflow-y-auto px-4 py-1">
			{@render children(settle, cancel)}
		</div>
	</Dialog.Content>
</Dialog.Root>
