<script lang="ts">
	import type { Snippet } from "svelte";
	import * as AlertDialog from "../alert-dialog/index.js";
	import { buttonVariants } from "../button/index.js";
	import { PHONE_DIALOG } from "../../phone-dialog.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * Asks before a destructive or outward action. The title names the thing ("Remove acme/web?"),
	 * the message says what happens, the confirm label repeats the verb ("Yes, remove"). Controlled
	 * by `open`; the confirm button waits while `onconfirm` runs (or while `busy`), and then neither
	 * button works and Escape and taps outside are ignored, so the outcome stays visible. The caller
	 * closes it (`open = false`) when the action is done, or leaves it open and shows the error in
	 * `details`. Escape, Cancel and a tap outside close it otherwise and return focus to whatever
	 * opened it. It is never taller than the screen: the message and `details` scroll between the title
	 * and the buttons, which stay in view. Below 640 px the same dialog sits at the bottom of the screen, full
	 * width, its buttons stacked, above the on-screen keyboard when the product runs `watchKeyboard`.
	 * Lifted from Defect Drainer's console (`ConfirmAction`); the phone placement is Deploybot's.
	 */
	let {
		open = $bindable(false),
		title,
		message,
		details,
		confirmLabel,
		cancelLabel,
		destructive = true,
		busy = false,
		confirmDisabled = false,
		focusCancel = false,
		holdOutside = false,
		onconfirm,
		oncancel,
		onCloseAutoFocus,
	}: {
		open?: boolean;
		title: string;
		message: string;
		/** Extra content under the message (what will be removed, an error, a type-to-confirm field). */
		details?: Snippet;
		confirmLabel: string;
		cancelLabel?: string;
		destructive?: boolean;
		busy?: boolean;
		/** Disables only the confirm button (the server refused and `details` says why). */
		confirmDisabled?: boolean;
		/** Put focus on Cancel when it opens (a confirm that spends money), not on the dialog. */
		focusCancel?: boolean;
		/** Ignore taps outside, e.g. while the dialog holds text the user typed. */
		holdOutside?: boolean;
		onconfirm: () => void | Promise<unknown>;
		oncancel?: () => void;
		/** Where focus goes on closing: prevent the default and focus something else when what opened it is gone. */
		onCloseAutoFocus?: (event: Event) => void;
	} = $props();

	let running = $state(false);
	let content = $state<HTMLElement | null>(null);
	const locked = $derived(busy || running);

	async function confirm() {
		running = true;
		try {
			await onconfirm();
		} finally {
			running = false;
		}
	}

</script>

<AlertDialog.Root
	bind:open
	onOpenChange={(next) => {
		if (!next) oncancel?.();
	}}
>
	<AlertDialog.Content
		bind:ref={content}
		class={cn("flex flex-col", PHONE_DIALOG)}
		onOpenAutoFocus={(e) => {
			if (!focusCancel) return;
			e.preventDefault();
			content?.querySelector<HTMLElement>("[data-confirm-cancel]")?.focus();
		}}
		{onCloseAutoFocus}
		escapeKeydownBehavior={locked ? "ignore" : "close"}
		interactOutsideBehavior={locked || holdOutside ? "ignore" : "close"}
	>
		<AlertDialog.Header class="shrink-0">
			<AlertDialog.Title class="wrap-anywhere">{title}</AlertDialog.Title>
		</AlertDialog.Header>
		<!-- Out to the dialog's edges and back in, so a field's focus ring is not cut off. A long name
		     wraps: the column is no wider than the dialog, and a label may break anywhere inside the caller's own grid. -->
		<div data-slot="confirm-body" class="-mx-4 -mt-5 -mb-1 grid min-h-0 grid-cols-1 content-start gap-4 overflow-y-auto px-4 py-1 break-words [&_label]:wrap-anywhere">
			<AlertDialog.Description class="text-center sm:text-left">{message}</AlertDialog.Description>
			{@render details?.()}
		</div>
		<AlertDialog.Footer class="shrink-0">
			<!-- bits-ui's Cancel ignores clicks while disabled but does not set the attribute; the child sets it. -->
			<AlertDialog.Cancel disabled={locked} class="max-sm:min-h-11" data-confirm-cancel>
				{#snippet child({ props })}
					<button {...props} type="button" disabled={locked}>{cancelLabel ?? kitText("cancel")}</button>
				{/snippet}
			</AlertDialog.Cancel>
			<button
				type="button"
				class={cn(buttonVariants({ variant: destructive ? "destructive" : "default" }), "max-sm:min-h-11")}
				disabled={locked || confirmDisabled}
				onclick={confirm}
			>
				{confirmLabel}
			</button>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
