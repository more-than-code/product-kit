<script lang="ts" module>
	/** `ended`: the other service no longer takes the stored token; connecting again repairs it. */
	export type ConnectionStatus = "disconnected" | "connected" | "ended";
	export type ConnectionDetail = { label: string; value: string };
</script>

<script lang="ts">
	import { Badge, type BadgeTone } from "../badge/index.js";
	import { Button } from "../button/index.js";
	import * as Card from "../card/index.js";
	import { Confirm } from "../confirm/index.js";
	import { Notice } from "../notice/index.js";
	import { cn } from "../../utils.js";

	/**
	 * One connection to another service (Defect Drainer for reports, Briefed's Gmail): its name, whether
	 * it stands, facts about it, and Connect or Disconnect, which asks first. It goes on a second page
	 * such as Connected apps, not among the rows of a Settings page. Every word is the product's and is
	 * shown as text. Who may open the page, the routes and the token stay in the product; no token or
	 * other secret belongs in `details`.
	 */
	let {
		title,
		headingId,
		level = 2,
		description,
		status,
		statusText,
		note,
		details = [],
		error,
		busy = false,
		connectLabel,
		connectHref,
		onconnect,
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
		level?: 2 | 3;
		/** What the connection is for. */
		description?: string;
		status: ConnectionStatus;
		/** The status in a word or two, on the badge. */
		statusText: string;
		/** More about the status. A warning while `ended`: say what stopped and to connect again. */
		note?: string;
		/** Facts such as the project's name or when it was connected. */
		details?: ConnectionDetail[];
		/** A connect or disconnect that did not work. */
		error?: string;
		/** Disables the buttons. */
		busy?: boolean;
		/** Shown unless connected; for `ended`, words such as "Connect again". */
		connectLabel: string;
		disconnectLabel: string;
		disconnectTitle: string;
		disconnectMessage: string;
		disconnectConfirmLabel: string;
		cancelLabel: string;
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
	const tones: Record<ConnectionStatus, BadgeTone> = { disconnected: "neutral", connected: "success", ended: "warning" };
	let confirming = $state(false);
	let heading: HTMLElement;

	async function disconnect() {
		try {
			await ondisconnect();
		} finally {
			confirming = false;
		}
	}

	// After a disconnect the button that opened the dialog is gone, so focus goes to the heading.
	function returnFocus(event: Event) {
		if (status !== "disconnected") return;
		event.preventDefault();
		heading.focus();
	}
</script>

<Card.Root data-slot="connection-panel" data-status={status} role="group" aria-labelledby={headingId ?? `${uid}-heading`} class={cn("w-full", className)}>
	<Card.Content class="flex flex-col gap-4">
		<div class="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
			<div class="flex min-w-0 flex-1 flex-col gap-2">
				<div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
					<svelte:element
						this={level === 2 ? "h2" : "h3"}
						bind:this={heading}
						id={headingId ?? `${uid}-heading`}
						tabindex="-1"
						class="min-w-0 text-base font-medium wrap-anywhere outline-none">{title}</svelte:element
					>
					<span role="status" data-slot="connection-status" class="flex min-w-0"><Badge variant="secondary" tone={tones[status]}>{statusText}</Badge></span>
				</div>
				{#if description}<p data-slot="connection-description" class="text-muted-foreground wrap-anywhere">{description}</p>{/if}
				{#if note && status !== "ended"}<p data-slot="connection-note" class="wrap-anywhere">{note}</p>{/if}
			</div>
			<div class="flex flex-col gap-2 sm:shrink-0 sm:flex-row">
				{#if status !== "connected"}
					{#if connectHref !== undefined}
						<Button data-connection="connect" data-sveltekit-reload href={connectHref} disabled={busy}>{connectLabel}</Button>
					{:else}
						<Button data-connection="connect" disabled={busy} aria-busy={busy} onclick={() => onconnect?.()}>{connectLabel}</Button>
					{/if}
				{/if}
				{#if status !== "disconnected"}
					<Button data-connection="disconnect" variant="outline" disabled={busy} onclick={() => (confirming = true)}>{disconnectLabel}</Button>
				{/if}
			</div>
		</div>
		{#if note && status === "ended"}<Notice tone="warning" text={note} />{/if}
		{#if error}<Notice tone="error" text={error} />{/if}
		{#if details.length}
			<dl data-slot="connection-details" class="grid gap-3 border-t border-border pt-4 sm:grid-cols-2">
				{#each details as detail}
					<div class="min-w-0">
						<dt class="text-xs text-muted-foreground wrap-anywhere">{detail.label}</dt>
						<dd class="mt-0.5 wrap-anywhere">{detail.value}</dd>
					</div>
				{/each}
			</dl>
		{/if}
	</Card.Content>
</Card.Root>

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
