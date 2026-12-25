<script lang="ts" module>
	/** A line or field as it is now. */
	export type CommentLine = {
		/** Its name for a person: "Scene 2, opening". */
		label: string;
		/** What it says: quoted in a new comment, and compared with what an old one quoted. */
		text?: string;
	};
	/** A label of `server/comments`' audiences, in words: `{ value: "team", label: "Our team only" }`. */
	export type CommentAudience = { value: string; label: string };
	/** The answers being written, by thread, each with the thread as it was then. */
	export type Drafts = SvelteMap<string, { thread: ThreadItem; text: string }>;
</script>

<script lang="ts">
	import { tick } from "svelte";
	import { SvelteMap } from "svelte/reactivity";
	import { Button } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import * as NativeSelect from "../native-select/index.js";
	import { Notice } from "../notice/index.js";
	import { ErrorState, LoadingState } from "../state/index.js";
	import { savedAt } from "../version-history/versions.js";
	import { cn } from "../../utils.js";
	import CommentBox from "./comment-box.svelte";
	import CommentThread from "./comment-thread.svelte";
	import { lastFirst, quoteOf, type Comments, type ThreadItem } from "./comments.svelte.js";

	/**
	 * A record's comments (`server/comments`): a box for a new one, then the open threads, with those
	 * on lines that are gone apart, and the closed ones on a press. Beside the record, under it on a
	 * phone, or in a sheet. Every string is shown as text.
	 */
	const uid = $props.id();
	let {
		comments,
		line,
		anchor = $bindable(""),
		version,
		audiences = [],
		onshow,
		oncompare,
		formatDate = savedAt,
		class: className,
	}: {
		/** From `createComments`. */
		comments: Comments;
		/** The line an anchor names, as it is now; null when it is gone. */
		line: (anchor: string) => CommentLine | null;
		/** The line whose comments show, and which a new one is about, set by a `CommentButton`; "" is all. */
		anchor?: string;
		/** The version the page shows, kept with a new comment. */
		version?: number;
		/** Who can see a comment, the first as the default. With one or none, there is no choice. */
		audiences?: readonly CommentAudience[];
		/** Goes to a line, from the name on its thread. */
		onshow?: (anchor: string) => void;
		/** Shows what changed since this version, in a `VersionCompare`. */
		oncompare?: (version: number) => void;
		/** The date and time in the person's own format. */
		formatDate?: (iso: string) => string;
		class?: string;
	} = $props();

	let root = $state<HTMLElement | null>(null);
	let audience = $state<string>();
	/** What is typed lives here: a line or a thread can go away under its box when the page reads again. */
	let typed = $state("");
	const drafts: Drafts = new SvelteMap();
	let showClosed = $state(false);
	let reading = $state<"idle" | "loading" | "failed">("idle");

	const here = $derived(anchor ? line(anchor) : null);
	const shown = (list: readonly ThreadItem[]) => (anchor ? list.filter((t) => t.anchor === anchor) : list);
	const isGone = (t: ThreadItem) => !!t.anchor && line(t.anchor) === null;
	/** Those that somebody else closed while an answer to them was being written: they stay. */
	const ended = $derived([...drafts.values()].map((d) => d.thread).filter((t) => !comments.open.some((o) => o.id === t.id)));
	const current = $derived(shown(ended.length === 0 ? comments.open : lastFirst([...comments.open, ...ended.map((t) => comments.closed.find((c) => c.id === t.id) ?? t)])));
	const open = $derived(current.filter((t) => !isGone(t)));
	const gone = $derived(current.filter(isGone));
	const closed = $derived(shown(comments.closed).filter((t) => !drafts.has(t.id)));
	const seenBy = $derived(audiences.find((a) => a.value === audience) ?? audiences[0]);

	async function start(text: string) {
		const on = anchor && here ? { anchor, quote: quoteOf(here.text ?? "") || undefined } : {};
		const thread = await comments.start({ text, version, audience: seenBy?.value || undefined, ...on });
		audience = undefined; // one comment for more people must not make the next one so
		await tick();
		root?.querySelector<HTMLElement>(`[data-thread="${thread.id}"]`)?.focus();
	}

	async function readClosed() {
		if (reading === "loading") return;
		reading = "loading";
		try {
			await comments.loadClosed();
			reading = "idle";
		} catch {
			reading = "failed"; // what failed is the product's to log
		}
	}
	function toggleClosed() {
		showClosed = !showClosed;
		if (showClosed && !comments.closedLoaded) void readClosed();
	}
</script>

{#snippet threads(list: readonly ThreadItem[], label: string)}
	<ul aria-label={label} class="flex flex-col gap-3">
		{#each list as thread (thread.id)}
			<CommentThread
				{thread}
				{comments}
				{drafts}
				ended={ended.some((t) => t.id === thread.id)}
				line={thread.anchor ? line(thread.anchor) : undefined}
				audience={audiences.length > 1 ? audiences.find((a) => a.value === (thread.audience ?? ""))?.label : undefined}
				{formatDate}
				{onshow}
				{oncompare}
				onmoved={() => root?.focus()}
			/>
		{/each}
	</ul>
{/snippet}

<section bind:this={root} data-slot="comment-panel" aria-label={kitText("comments")} tabindex="-1" class={cn("flex min-w-0 flex-col gap-4 outline-none", className)}>
	{#if anchor}
		<Button variant="outline" size="sm" class="self-start" onclick={() => ((anchor = ""), root?.focus())}>{kitText("comments_all")}</Button>
	{/if}
	{#if !anchor || here}
		<CommentBox label={here ? kitText("comment_on", { line: here.label }) : kitText("comment_on_all")} sendLabel={kitText("comment_send")} bind:text={typed} send={start}>
			{#if audiences.length > 1}
				<div class="flex flex-col gap-1">
					<label for="{uid}-audience" class="text-muted-foreground text-xs">{kitText("comment_who_sees")}</label>
					<NativeSelect.Root id="{uid}-audience" class="w-full" bind:value={() => seenBy?.value ?? "", (next) => (audience = next)}>
						{#each audiences as { value, label } (value)}<NativeSelect.Option {value}>{label}</NativeSelect.Option>{/each}
					</NativeSelect.Root>
				</div>
			{/if}
		</CommentBox>
	{/if}

	{#if comments.status === "loading"}<LoadingState />{/if}
	{#if comments.status === "failed"}<ErrorState message={kitText("comments_failed")} onretry={() => comments.load()} />{/if}
	{#if open.length > 0}{@render threads(open, kitText("comments"))}
	{:else if gone.length === 0 && comments.status === "ready"}<p class="text-muted-foreground text-sm">{kitText("comments_none")}</p>{/if}
	{#if gone.length > 0}
		<div class="flex flex-col gap-3">
			<p class="text-sm font-medium">{kitText("comments_gone")}</p>
			{@render threads(gone, kitText("comments_gone"))}
		</div>
	{/if}
	{#if comments.status !== "loading"}
		<Button variant="outline" size="sm" class="self-start" aria-expanded={showClosed} onclick={toggleClosed}
			>{kitText(showClosed ? "comments_closed_hide" : "comments_closed_show")}</Button
		>
		{#if showClosed}
			{#if closed.length > 0}{@render threads(closed, kitText("comments_closed"))}
			{:else if comments.closedLoaded && !comments.moreClosed}<p class="text-muted-foreground text-sm">{kitText("comments_closed_none")}</p>{/if}
			{#if reading === "loading"}<LoadingState />{/if}
			{#if reading === "failed"}<Notice tone="error" text={kitText("comments_failed")} />{/if}
			{#if reading !== "loading" && (comments.moreClosed || reading === "failed")}
				<Button variant="outline" size="sm" class="self-start" onclick={readClosed}>{kitText(reading === "failed" ? "try_again" : "comments_closed_more")}</Button>
			{/if}
		{/if}
	{/if}
</section>
