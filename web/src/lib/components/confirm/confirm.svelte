<script lang="ts">
	import type { Snippet } from "svelte";
	import * as AlertDialog from "../alert-dialog/index.js";
	import { Button, buttonVariants } from "../button/index.js";
	import { PhoneSheet } from "../phone-sheet/index.js";
	import { phone } from "../../phone.js";
	import { cn } from "../../utils.js";

	/**
	 * Asks before a destructive or outward action: a centred dialog at 640 px and wider, a bottom
	 * sheet below, with the confirm and Cancel buttons stacked full width. The title names the thing
	 * ("Remove acme/web?"), the message says what happens, the confirm label repeats the verb
	 * ("Yes, remove"). Controlled by `open`; the confirm button waits while `onconfirm` runs (or
	 * while `busy`), and the dialog cannot be dismissed then, so its outcome stays visible. Escape,
	 * Cancel and a tap outside close it and return focus to whatever opened it. `onconfirm` closes
	 * it (set `open` false) when it is done, or leaves it open to show an error in `details`.
	 * Lifted from Defect Drainer's console (`ConfirmAction`).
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
		/** Extra content under the message (what will be removed, an error). */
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
		if (locked) return;
		running = true;
		try {
			await onconfirm();
		} finally {
			running = false;
		}
	}

	function onOpenChange(next: boolean) {
		if (!next) oncancel?.();
	}

	function onOpenAutoFocus(event: Event) {
		if (!focusCancel) return;
		event.preventDefault();
		const root = (event.target as HTMLElement | null) ?? content;
		root?.querySelector<HTMLElement>("[data-confirm-cancel]")?.focus();
	}
</script>

{#if phone.current}
	<PhoneSheet bind:open {title} {onOpenChange} {onOpenAutoFocus} dismissible={!locked} {holdOutside}>
		<div class="flex flex-col gap-4 px-2 pt-1">
			<p class="text-muted-foreground text-sm break-words">{message}</p>
			{@render details?.()}
			<div class="flex flex-col gap-2">
				<Button
					variant={destructive ? "destructive" : "default"}
					class="h-11 w-full"
					disabled={locked || confirmDisabled}
					aria-busy={locked || undefined}
					onclick={confirm}>{confirmLabel}</Button
				>
				<Button
					variant="outline"
					class="h-11 w-full"
					disabled={locked}
					data-confirm-cancel
					onclick={() => {
						open = false;
						oncancel?.();
					}}>{cancelLabel}</Button
				>
			</div>
		</div>
	</PhoneSheet>
{:else}
	<AlertDialog.Root bind:open {onOpenChange}>
		<AlertDialog.Content
			bind:ref={content}
			{onOpenAutoFocus}
			escapeKeydownBehavior={locked ? "ignore" : "close"}
			interactOutsideBehavior={locked || holdOutside ? "ignore" : "close"}
		>
			<AlertDialog.Header>
				<AlertDialog.Title>{title}</AlertDialog.Title>
				<AlertDialog.Description class="break-words">{message}</AlertDialog.Description>
			</AlertDialog.Header>
			{@render details?.()}
			<AlertDialog.Footer>
				<AlertDialog.Cancel disabled={locked} data-confirm-cancel>{cancelLabel}</AlertDialog.Cancel>
				<button
					type="button"
					class={cn(buttonVariants({ variant: destructive ? "destructive" : "default" }))}
					disabled={locked || confirmDisabled}
					aria-busy={locked || undefined}
					onclick={confirm}
				>
					{confirmLabel}
				</button>
			</AlertDialog.Footer>
		</AlertDialog.Content>
	</AlertDialog.Root>
{/if}
