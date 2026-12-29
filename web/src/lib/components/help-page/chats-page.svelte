<script lang="ts" module>
	export type PastChat = {
		id: string;
		title: string;
		/** ISO 8601, of its last message. */
		updatedAt: string;
	};
</script>

<script lang="ts">
	import type { Snippet } from "svelte";
	import { Button } from "../button/index.js";
	import { Confirm } from "../confirm/index.js";
	import { Notice } from "../notice/index.js";
	import { PageHeader } from "../page-header/index.js";
	import { EmptyState, ErrorState, LoadingState } from "../state/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The person's own chats with the assistant, to go on with one or delete it. View only: the product
	 * reads the list, opens a chat in its `ChatPanel` and deletes it. A chat's title is shown as text.
	 */
	const uid = $props.id();
	let {
		title,
		subtitle,
		before,
		chats,
		failed = false,
		formatDate,
		onretry,
		onopen,
		ondelete,
	}: {
		/** "My chats". */
		title: string;
		/** Who can read them and how long they are kept. */
		subtitle?: string;
		/** Above the title: breadcrumbs, as this page is under Help and feedback. */
		before?: Snippet;
		/** Newest first. Null until the list has loaded. */
		chats: readonly PastChat[] | null;
		/** The latest read of the list failed: said above the last list that loaded, if any. */
		failed?: boolean;
		/** The date in the person's own format. */
		formatDate: (iso: string) => string;
		/** Reads the list again. */
		onretry: () => unknown;
		/** Opens the chat in the assistant. Reject when it could not be read. */
		onopen: (chat: PastChat) => unknown;
		/** Deletes the chat, after the person said yes, and takes it out of `chats`. Reject when it failed. */
		ondelete: (chat: PastChat) => Promise<unknown>;
	} = $props();

	let root: HTMLElement;
	/** The chat that could not be opened: said in its row, as the list can be longer than the screen. */
	let openFailed = $state<string | null>(null);
	let deleting = $state.raw<PastChat | null>(null);
	let asking = $state(false);
	let deleteFailed = $state(false);

	async function open(chat: PastChat) {
		openFailed = null;
		try {
			await onopen(chat);
		} catch {
			openFailed = chat.id; // what failed is the product's to log
		}
	}

	function ask(chat: PastChat) {
		deleting = chat;
		deleteFailed = false;
		asking = true;
	}

	async function remove() {
		if (!deleting) return;
		deleteFailed = false;
		try {
			await ondelete(deleting);
			asking = false;
		} catch {
			deleteFailed = true;
		}
	}
</script>

<div bind:this={root} data-slot="chats-page" tabindex="-1" class="min-w-0 outline-none">
	<PageHeader {title} {subtitle} {before} />
	<div class="grid max-w-prose grid-cols-1 gap-3">
		{#if failed}<ErrorState message={kitText("chats_failed")} {onretry} />{/if}
		{#if !chats}
			{#if !failed}<LoadingState />{/if}
		{:else if chats.length === 0}
			{#if !failed}<EmptyState title={kitText("chats_empty")} />{/if}
		{:else}
			<ul class="divide-y rounded-lg border">
				{#each chats as chat, i (chat.id)}
					<li data-chat-id={chat.id} class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2 px-3 py-2">
						<div class="min-w-40 flex-1">
							<p id="{uid}-{i}" class="line-clamp-2 text-sm wrap-anywhere">{chat.title}</p>
							<p class="text-muted-foreground text-xs"><time datetime={chat.updatedAt}>{formatDate(chat.updatedAt)}</time></p>
						</div>
						<div class="flex gap-2">
							<Button id="{uid}-{i}-open" aria-labelledby="{uid}-{i}-open {uid}-{i}" variant="outline" size="sm" onclick={() => open(chat)}
								>{kitText("chats_open")}</Button
							>
							<Button id="{uid}-{i}-delete" aria-labelledby="{uid}-{i}-delete {uid}-{i}" variant="outline" size="sm" onclick={() => ask(chat)}
								>{kitText("chats_delete")}</Button
							>
						</div>
						{#if openFailed === chat.id}<Notice tone="error" class="w-full" text={kitText("chats_open_failed")} />{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</div>

<Confirm
	bind:open={asking}
	title={kitText("chats_delete_title", { title: deleting?.title ?? "" })}
	message={kitText("chats_delete_message")}
	confirmLabel={kitText("chats_delete")}
	onconfirm={remove}
	onCloseAutoFocus={(event) => {
		// The button that asked went away with its chat.
		if (chats?.some((chat) => chat.id === deleting?.id)) return;
		event.preventDefault();
		root.focus();
	}}
>
	{#snippet details()}
		{#if deleteFailed}<Notice tone="error" text={kitText("chats_delete_failed")} />{/if}
	{/snippet}
</Confirm>
