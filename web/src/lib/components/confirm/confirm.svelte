<script lang="ts">
	import type { Snippet } from "svelte";
	import * as AlertDialog from "../alert-dialog/index.js";
	import { buttonVariants } from "../button/index.js";
	import { cn } from "../../utils.js";

	/**
	 * Asks before a destructive or outward action. The title names the thing ("Remove acme/web?"),
	 * the message says what happens, the confirm label repeats the verb ("Yes, remove"). Controlled
	 * by `open`; the confirm button waits while `onconfirm` runs (or while `busy`), and then neither
	 * button works and Escape and taps outside are ignored, so the outcome stays visible. The caller
	 * closes it (`open = false`) when the action is done, or leaves it open and shows the error in
	 * `details`. Escape, Cancel and a tap outside close it otherwise and return focus to whatever
	 * opened it. Below 640 px the same dialog sits at the bottom of the screen, full width, its
	 * buttons stacked, above the on-screen keyboard when the product runs `watchKeyboard`.
	 * Lifted from Defect Drainer's console (`ConfirmAction`); the phone placement is Deploybot's.
	 */
	let {
		open = $bindable(false),
		title,
		message,
		details,
		confirmLabel,
		cancelLabel = "Cancel",
		destructive = true,
		busy = false,
		confirmDisabled = false,
		focusCancel = false,
		holdOutside = false,
		onconfirm,
		oncancel,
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

	/** Deploybot's phone rule for dialogs (its `app.css`), as classes: a sheet at the bottom. `!` beats the content's `data-[size=default]:max-w-xs`. */
	const PHONE =
		"max-sm:top-auto max-sm:bottom-[var(--keyboard-inset,0px)] max-sm:left-0 max-sm:translate-x-0 max-sm:translate-y-0 max-sm:w-full max-sm:max-w-none! max-sm:max-h-[min(85dvh,calc(100dvh-var(--keyboard-inset,0px)-1rem))] max-sm:overflow-y-auto max-sm:rounded-b-none max-sm:rounded-t-2xl max-sm:pb-[max(1rem,env(safe-area-inset-bottom))]";
</script>

<AlertDialog.Root
	bind:open
	onOpenChange={(next) => {
		if (!next) oncancel?.();
	}}
>
	<AlertDialog.Content
		bind:ref={content}
		class={PHONE}
		onOpenAutoFocus={(e) => {
			if (!focusCancel) return;
			e.preventDefault();
			content?.querySelector<HTMLElement>("[data-confirm-cancel]")?.focus();
		}}
		escapeKeydownBehavior={locked ? "ignore" : "close"}
		interactOutsideBehavior={locked || holdOutside ? "ignore" : "close"}
	>
		<AlertDialog.Header>
			<AlertDialog.Title class="break-words">{title}</AlertDialog.Title>
			<AlertDialog.Description class="break-words">{message}</AlertDialog.Description>
		</AlertDialog.Header>
		{@render details?.()}
		<AlertDialog.Footer>
			<!-- bits-ui's Cancel ignores clicks while disabled but does not set the attribute; the child sets it. -->
			<AlertDialog.Cancel disabled={locked} class="max-sm:min-h-11" data-confirm-cancel>
				{#snippet child({ props })}
					<button {...props} type="button" disabled={locked}>{cancelLabel}</button>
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
