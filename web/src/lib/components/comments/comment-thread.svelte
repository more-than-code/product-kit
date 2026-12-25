<script lang="ts">
	import { tick } from "svelte";
	import { Badge } from "../badge/index.js";
	import { Button } from "../button/index.js";
	import { Confirm } from "../confirm/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import VisibleText from "../text-diff/visible-text.svelte";
	import { byText } from "../version-history/index.js";
	import CommentBox from "./comment-box.svelte";
	import { commentErrorText, quoteOf, type CommentItem, type Comments, type ThreadItem } from "./comments.svelte.js";
	import type { CommentLine, Drafts } from "./comment-panel.svelte";
	import { readAnswer } from "../i18n/error-text.js";

	// One thread of the panel.
	const uid = $props.id();
	let {
		thread,
		line,
		comments,
		drafts,
		ended = false,
		audience,
		formatDate,
		onshow,
		oncompare,
		onmoved,
	}: {
		thread: ThreadItem;
		/** The line as it is now; null when it is gone, undefined for the whole record. */
		line: CommentLine | null | undefined;
		comments: Comments;
		/** The answers being written, by thread. */
		drafts: Drafts;
		/** Somebody else closed it while an answer was being written, so it is still here. */
		ended?: boolean;
		/** The label of who sees it. */
		audience?: string;
		formatDate: (iso: string) => string;
		onshow?: (anchor: string) => void;
		oncompare?: (version: number) => void;
		/** It was closed or opened, so it is in another list now. */
		onmoved: () => void;
	} = $props();

	const answering = $derived(drafts.has(thread.id));
	/** The box was opened by a press just now: it takes the focus. */
	let pressed = $state(false);
	const isClosed = $derived(!!thread.closed || ended);
	let busy = $state(false);
	let failure = $state.raw<{ error: unknown } | null>(null);
	let asked = $state.raw<CommentItem | null>(null);
	let open = $state(false);
	let refused = $state.raw<{ error: unknown } | null>(null);
	let row = $state<HTMLElement | null>(null);

	const changed = $derived(!!line && line.text !== undefined && !!thread.quote && quoteOf(line.text) !== thread.quote);

	async function move() {
		if (busy) return;
		busy = true;
		failure = null;
		try {
			if (isClosed) await comments.reopen(thread.id);
			else {
				await comments.close(thread.id);
				drafts.delete(thread.id);
			}
			await tick();
			const box = row?.querySelector("textarea");
			if (box) box.focus();
			else onmoved();
		} catch (error) {
			failure = { error };
		} finally {
			busy = false;
		}
	}

	async function doneAnswering() {
		drafts.delete(thread.id);
		await tick();
		row?.querySelector<HTMLElement>("[data-answer]")?.focus();
	}

	async function remove() {
		if (!asked) return;
		refused = null;
		try {
			await comments.remove(thread.id, asked.id);
			open = false;
		} catch (error) {
			refused = { error };
		}
	}
</script>

<li
	bind:this={row}
	tabindex="-1"
	data-thread={thread.id}
	aria-labelledby="{uid}-line"
	class="bg-card text-card-foreground flex min-w-0 flex-col gap-3 rounded-lg border p-4 text-sm outline-none"
>
	<div class="flex flex-col gap-2">
		<div class="flex items-start gap-2">
			<div class="flex min-h-7 min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1 max-sm:min-h-11">
				<span id="{uid}-line" class="min-w-0 font-medium wrap-anywhere">
					{#if line && onshow && thread.anchor}
						<button type="button" class="focus-visible:outline-ring text-left underline underline-offset-4 focus-visible:outline-2 max-sm:min-h-11" onclick={() => onshow(thread.anchor!)}
							>{line.label}</button
						>
					{:else}{line === undefined ? kitText("comment_whole") : (line?.label ?? kitText("comment_line_gone"))}{/if}
				</span>
				{#if audience}<Badge variant="outline">{audience}</Badge>{/if}
				{#if isClosed}<Badge variant="secondary">{kitText("comment_closed")}</Badge>{/if}
			</div>
			<Button variant="outline" size="sm" aria-describedby="{uid}-line" aria-busy={busy} onclick={move}
				>{kitText(isClosed ? "comment_reopen" : "comment_close")}</Button
			>
		</div>
		{#if failure}<p role="alert" class="text-destructive">{commentErrorText(failure.error)}</p>{/if}
		{#if thread.quote}
			<blockquote dir="auto" class="text-muted-foreground border-l-2 pl-3 wrap-anywhere whitespace-pre-wrap"><VisibleText text={thread.quote} /></blockquote>
		{/if}
		{#if thread.version || changed}
			<div class="text-muted-foreground flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
				{#if thread.version}<span>{kitText("comment_version", { number: thread.version })}</span>{/if}
				{#if changed}
					<span>{kitText("comment_changed")}</span>
				{/if}
				{#if thread.version && oncompare && (changed || line === null)}
					<Button variant="outline" size="sm" aria-describedby="{uid}-line" onclick={() => oncompare(thread.version!)}>{kitText("comment_see_change")}</Button>
				{/if}
			</div>
		{/if}
	</div>

	<ul class="flex flex-col gap-3">
		{#each thread.comments as comment (comment.id)}
			<li data-comment={comment.id} class="flex min-w-0 flex-col gap-1">
				<div class="text-muted-foreground flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
					<bdi class="text-foreground min-w-0 font-medium wrap-anywhere">{byText(comment.by)}</bdi>
					{#if comment.by.agent}<Badge variant="secondary">{kitText("agent")}</Badge>{/if}
					<time datetime={comment.at}>{formatDate(comment.at)}</time>
				</div>
				{#if comment.deleted}<p class="text-muted-foreground italic">{kitText("comment_deleted")}</p>
				{:else}<p dir="auto" class="wrap-anywhere whitespace-pre-wrap"><VisibleText text={comment.text} /></p>{/if}
				{#if comment.mine && !comment.deleted}
					<Button
						variant="ghost"
						size="sm"
						class="text-muted-foreground -ml-2.5 self-start"
						onclick={() => {
							asked = comment;
							refused = null;
							open = true;
						}}>{kitText("comment_delete")}</Button
					>
				{/if}
			</li>
		{/each}
	</ul>

	{#if thread.closed}
		<p class="text-muted-foreground text-xs"><bdi>{kitText("comment_closed_by", { name: byText(thread.closed.by), date: formatDate(thread.closed.at) })}</bdi></p>
	{/if}
	{#if answering}
		<CommentBox
			label={kitText("comment_your_answer")}
			sendLabel={kitText("comment_answer")}
			autofocus={pressed}
			notice={ended ? kitText("comment_error_closed") : undefined}
			bind:text={() => drafts.get(thread.id)?.text ?? "", (text) => drafts.has(thread.id) && drafts.set(thread.id, { thread, text })}
			oncancel={doneAnswering}
			send={async (text) => {
				try {
					await comments.answer(thread.id, text);
				} catch (error) {
					if (readAnswer(error).code === "thread_closed") void comments.load(); // so that it offers Reopen
					throw error;
				}
				await doneAnswering();
			}}
		>
			{#if audience}
				<p class="text-muted-foreground flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">{kitText("comment_who_sees")} <Badge variant="outline">{audience}</Badge></p>
			{/if}
		</CommentBox>
	{/if}
	{#if !answering && !isClosed}
		<Button data-answer variant="outline" size="sm" class="self-start" aria-describedby="{uid}-line" onclick={() => ((pressed = true), drafts.set(thread.id, { thread, text: "" }))}
			>{kitText("comment_answer")}</Button
		>
	{/if}
</li>

<Confirm
	bind:open
	title={kitText("comment_delete_title")}
	message={kitText("comment_delete_message")}
	confirmLabel={kitText("comment_delete")}
	onconfirm={remove}
	onCloseAutoFocus={(event) => {
		// The pressed button goes with the text.
		event.preventDefault();
		(row?.querySelector<HTMLElement>(`[data-comment="${asked?.id}"] button`) ?? row)?.focus();
	}}
>
	{#snippet details()}
		{#if refused}<p role="alert" class="text-destructive text-sm">{commentErrorText(refused.error)}</p>{/if}
	{/snippet}
</Confirm>
