<script lang="ts">
	import { Badge } from "../badge/index.js";
	import { Button } from "../button/index.js";
	import { Confirm } from "../confirm/index.js";
	import { Notice } from "../notice/index.js";
	import { RowMenu } from "../row-menu/index.js";
	import { cn } from "../../utils.js";
	import { STATUS_TONES, type ConnectionStatus } from "./connection.js";

	/**
	 * One connection as a row, for a page that lists them (Connected apps): its name, status and
	 * description, a Connect button in plain sight unless it is connected, and a ⋯ menu with Disconnect,
	 * which asks first. Rows go in a `SettingsGroup` at the top of the page, above its lists (README, "Page
	 * layout"). `ConnectionPanel` is the same thing as a card with details, for a page about one
	 * connection. Every word is the product's and is shown as text; so are the state and what the buttons do.
	 */
	let {
		title,
		headingId,
		description,
		status,
		statusText,
		note,
		error,
		busy = false,
		connectLabel,
		connectHref,
		onconnect,
		menuLabel,
		disconnectLabel,
		disconnectTitle,
		disconnectMessage,
		disconnectConfirmLabel,
		cancelLabel,
		ondisconnect,
		class: className,
	}: {
		title: string;
		headingId?: string;
		/** What the connection is for. */
		description?: string;
		status: ConnectionStatus;
		/** The status in a word or two, on the badge. */
		statusText: string;
		/** More about the status: the account and since when, or what stopped while `ended`. */
		note?: string;
		/** A connect or disconnect that did not work. */
		error?: string;
		/** Disables the button and the menu. */
		busy?: boolean;
		/** Shown unless connected; for `ended`, words such as "Reconnect". */
		connectLabel: string;
		/** The ⋯ button's accessible name, such as "More actions for Gmail". */
		menuLabel: string;
		disconnectLabel: string;
		disconnectTitle: string;
		disconnectMessage: string;
		disconnectConfirmLabel: string;
		cancelLabel?: string;
		/**
		 * Runs after the person confirms. The dialog waits for it, then closes. It catches its own failure and
		 * sets `error`: a rejection is not handled here.
		 */
		ondisconnect: () => void | Promise<unknown>;
		class?: string;
	} & (
		| { /** The product's route that sends the browser to the service. */ connectHref: string; onconnect?: undefined }
		| { connectHref?: undefined; onconnect: () => void }
	) = $props();

	const uid = $props.id();
	const nameId = $derived(headingId ?? `${uid}-heading`);
	const CONNECT = "max-sm:order-last max-sm:basis-full";
	let confirming = $state(false);
	let heading: HTMLElement;

	async function disconnect() {
		try {
			await ondisconnect();
		} finally {
			confirming = false;
		}
	}

	// After a disconnect the menu that opened the dialog is gone, so focus goes to the name.
	function returnFocus(event: Event) {
		if (status !== "disconnected") return;
		event.preventDefault();
		heading.focus();
	}
</script>

<div data-slot="connection-row" data-status={status} role="group" aria-labelledby={nameId} class={cn("flex min-w-0 flex-col gap-3 px-4 py-3", className)}>
	<!-- On a phone the button takes a line of its own under the text, and the menu stays in the corner. -->
	<div class="flex min-w-0 flex-wrap items-start gap-3 sm:flex-nowrap">
		<div class="min-w-0 flex-1">
			<div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
				<h3 bind:this={heading} id={nameId} tabindex="-1" class="min-w-0 text-sm font-medium wrap-anywhere outline-none">{title}</h3>
				<span role="status" data-slot="connection-status" class="flex min-w-0"><Badge variant="secondary" tone={STATUS_TONES[status]}>{statusText}</Badge></span>
			</div>
			{#if description}<p data-slot="connection-description" class="mt-1 text-sm text-muted-foreground wrap-anywhere">{description}</p>{/if}
			{#if note}<p data-slot="connection-note" class="mt-1 text-xs wrap-anywhere">{note}</p>{/if}
		</div>
		{#if status !== "connected"}
			{#if connectHref !== undefined}
				<Button data-connection="connect" data-sveltekit-reload variant="outline" class={CONNECT} href={connectHref} disabled={busy} aria-describedby={nameId}>{connectLabel}</Button>
			{:else}
				<Button data-connection="connect" variant="outline" class={CONNECT} disabled={busy} aria-busy={busy} aria-describedby={nameId} onclick={() => onconnect?.()}>{connectLabel}</Button>
			{/if}
		{/if}
		{#if status !== "disconnected"}
			<!-- The 44 px button reaches into the row's padding, so its dots line up with the name. -->
			<div class="flex shrink-0 max-sm:-my-2.5 max-sm:-mr-2.5">
				<RowMenu
					label={menuLabel}
					subject={title}
					disabled={busy}
					items={[{ key: "disconnect", label: disconnectLabel, destructive: true, onselect: () => (confirming = true) }]}
				/>
			</div>
		{/if}
	</div>
	{#if error}<Notice tone="error" text={error} />{/if}
</div>

<Confirm
	bind:open={confirming}
	title={disconnectTitle}
	message={disconnectMessage}
	confirmLabel={disconnectConfirmLabel}
	{cancelLabel}
	focusCancel
	onconfirm={disconnect}
	onCloseAutoFocus={returnFocus}
/>
