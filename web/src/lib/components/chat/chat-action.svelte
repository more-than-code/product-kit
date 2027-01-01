<script lang="ts">
	import { untrack } from "svelte";
	import ArrowRight from "@lucide/svelte/icons/arrow-right";
	import Ban from "@lucide/svelte/icons/ban";
	import Check from "@lucide/svelte/icons/check";
	import Clock from "@lucide/svelte/icons/clock";
	import ExternalLink from "@lucide/svelte/icons/external-link";
	import KeyRound from "@lucide/svelte/icons/key-round";
	import Replace from "@lucide/svelte/icons/replace";
	import Undo2 from "@lucide/svelte/icons/undo-2";
	import X from "@lucide/svelte/icons/x";
	import { AgentProgress } from "../agent-progress/index.js";
	import ApprovalLevel from "../approval/approval-level.svelte";
	import ApprovalTouches from "../approval/approval-touches.svelte";
	import { sitePath } from "../approval/href.js";
	import { Button } from "../button/index.js";
	import { Notice } from "../notice/index.js";
	import VisibleText from "../text-diff/visible-text.svelte";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { hasReview, momentOf, type ChatActions } from "./chat-actions.svelte.js";
	import type { ChatCard } from "./chat-messages.svelte";
	import { countdown } from "./countdown.js";

	/**
	 * A change the agent prepared, waiting for the person (README, "A change the agent prepared"): what it
	 * is, how serious, what it touches, where, every field it changes, then Confirm and Cancel, or Review
	 * when the person answers on a page of its own. After the decision it shows how it ended. Everything on it is the product's stored record, shown as text.
	 */
	let { actions, card, class: className }: { actions: ChatActions; card: ChatCard; class?: string } = $props();

	/** A press meant for what stood here a moment ago must not confirm a change. */
	const CONFIRM_AFTER_MS = 1500;
	/** How often a request that is answered on its page is read again while the tab is in view. */
	const READ_EVERY_MS = 10_000;

	const uid = $props.id();
	let now = $state(Date.now());
	let ready = $state(false);
	let root = $state<HTMLElement | null>(null);
	let heading = $state<HTMLElement | null>(null);

	const shown = $derived(actions.shown(card, now));
	const record = $derived(shown?.record);
	const stage = $derived(shown?.state);
	const waiting = $derived(stage === "waiting");
	const undecided = $derived(waiting && shown?.step === undefined);
	const review = $derived(!!record && hasReview(record));
	const page = $derived(sitePath(record?.review));
	const muted = $derived(stage === "declined" || stage === "withdrawn" || stage === "cancelled" || stage === "expired" || stage === "replaced" || stage === "unknown");
	const ends = $derived(momentOf(record?.expiresAt));
	const impact = $derived({ reason: "", ...record?.impact, severity: record?.impact?.severity ?? "high", touches: record?.impact?.touches ?? {} });
	const since = $derived(momentOf(record?.startedAt) || shown?.since);

	const STATUS = {
		done: { icon: Check, word: "chat_action_done", tone: "text-success" },
		failed: { icon: X, word: "chat_action_failed", tone: "text-destructive" },
		cancelled: { icon: Ban, word: "chat_action_cancelled", tone: "text-muted-foreground" },
		expired: { icon: Clock, word: "chat_action_ended", tone: "text-muted-foreground" },
		approved: { icon: Check, word: "chat_action_approved", tone: "text-success" },
		declined: { icon: Ban, word: "chat_action_declined", tone: "text-muted-foreground" },
		withdrawn: { icon: Undo2, word: "chat_action_withdrawn", tone: "text-muted-foreground" },
		replaced: { icon: Replace, word: "chat_action_replaced", tone: "text-muted-foreground" },
		unknown: { icon: Clock, word: "chat_action_ended", tone: "text-muted-foreground" },
	} as const;
	const NOTHING = { cancelled: "chat_action_cancelled_text", expired: "chat_action_ended_text", replaced: "chat_action_replaced_text" } as const;

	const ERROR = { no_answer: "chat_action_no_answer", cancel_lost: "chat_action_cancel_lost", passkey: "chat_action_passkey_failed" } as const;

	const status = $derived(stage && stage !== "waiting" && stage !== "running" ? STATUS[stage] : undefined);
	/** That nothing changed is said only where the page knows it: of a request, only the product's own text can. */
	const ending = $derived.by(() => {
		if (review) return (stage === "cancelled" || stage === "expired" || stage === "replaced") && !record?.result && !record?.resultText ? kitText("chat_action_over") : undefined;
		if (stage !== "cancelled" && stage !== "expired" && stage !== "replaced") return stage === "unknown" ? kitText("chat_action_over") : undefined;
		return kitText(shown?.unsure && stage !== "cancelled" ? "chat_action_over" : NOTHING[stage]);
	});

	$effect(() => {
		if (!undecided || ends === undefined) return;
		now = Date.now();
		const timer = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(timer);
	});

	// Each time the buttons come, and only from when the card is on the screen.
	$effect(() => {
		if (!undecided || !root) return;
		let timer: ReturnType<typeof setTimeout> | undefined;
		const begin = () => (timer ??= setTimeout(() => (ready = true), CONFIRM_AFTER_MS));
		const cancel = () => {
			clearTimeout(timer);
			timer = undefined;
		};
		const watch = typeof IntersectionObserver === "undefined" ? undefined : new IntersectionObserver((entries) => (entries.at(-1)?.isIntersecting ? begin() : cancel()));
		if (watch) watch.observe(root);
		else begin();
		return () => {
			watch?.disconnect();
			cancel();
			ready = false;
		};
	});

	// A request is answered on another page, so the card asks how it stands: now, when the person is back, and every so often.
	const unanswered = $derived(review && record?.state === "waiting" ? record.id : undefined);
	$effect(() => {
		const id = unanswered;
		if (id === undefined) return;
		const read = () => {
			if (!document.hidden) void untrack(() => actions.refresh(id));
		};
		read();
		// Past its end by this clock it is asked once more, and then only when the person comes back.
		const timer = waiting ? setInterval(read, READ_EVERY_MS) : undefined;
		window.addEventListener("focus", read);
		document.addEventListener("visibilitychange", read);
		return () => {
			clearInterval(timer);
			window.removeEventListener("focus", read);
			document.removeEventListener("visibilitychange", read);
		};
	});

	// Review goes away when the answer comes; the focus stays on the card.
	$effect.pre(() => {
		if (!waiting && root?.contains(document.activeElement) && document.activeElement?.matches("[data-action=review]")) heading?.focus({ preventScroll: true });
	});

	/** How it ended, told once to a screen reader when it changes. */
	let told = $state("");
	let before = untrack(() => stage);
	$effect(() => {
		if (stage === before) return;
		before = stage;
		told = status ? [kitText(status.word), record?.result, record?.resultText, ending].filter(Boolean).join(". ") : "";
	});

	function decide(run: (id: string) => Promise<void>) {
		if (!record) return;
		// The pressed button goes away; the focus stays on the card, and never lands on Confirm.
		heading?.focus({ preventScroll: true });
		void run.call(actions, record.id);
	}
</script>

{#snippet words(text: string)}<bdi><VisibleText {text} /></bdi>{/snippet}

{#if shown && record}
	<section
		bind:this={root}
		data-slot="chat-action"
		data-state={stage}
		aria-labelledby="{uid}-title"
		class={cn("bg-card text-card-foreground flex min-w-0 flex-col gap-3 rounded-xl border p-4 text-sm", className)}
	>
		<p class="sr-only" role="status">{told}</p>
		{#if status}
			{@const Icon = status.icon}
			<p data-slot="chat-action-status" class={cn("flex items-center gap-2 font-medium", status.tone)}><Icon class="size-4 shrink-0" aria-hidden="true" />{kitText(status.word)}</p>
		{/if}
		<h3 bind:this={heading} id="{uid}-title" tabindex="-1" class={cn("text-base font-semibold wrap-anywhere outline-none", muted && "text-muted-foreground line-through")}>
			{@render words(record.title)}
		</h3>

		{#if waiting}
			<ApprovalLevel {impact} />
			<ApprovalTouches {impact} />
		{/if}

		{#if !muted}
			{#if record.where?.length}
				<dl data-slot="chat-action-where" class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5">
					{#each record.where as row, i (i)}
						<dt class="text-muted-foreground max-w-32 wrap-anywhere">{@render words(row.label)}</dt>
						<dd class="wrap-anywhere whitespace-pre-wrap">{@render words(row.value)}</dd>
					{/each}
				</dl>
			{/if}
			{#if (waiting || stage === "running") && record.changes?.length}
				{@const count = record.changes.length}
				<div data-slot="chat-action-changes" class="flex flex-col gap-2 border-t pt-3">
					<p id="{uid}-changes" class="font-medium">{count === 1 ? kitText("chat_action_change") : kitText("chat_action_changes", { count })}</p>
					<dl aria-labelledby="{uid}-changes" class="flex flex-col gap-2">
						{#each record.changes as change, i (i)}
							<div data-slot="chat-action-change" class="min-w-0">
								<dt class="text-muted-foreground text-xs wrap-anywhere">{@render words(change.label)}</dt>
								<dd class="flex flex-wrap items-center gap-x-2">
									{#if change.before}
										<span class="sr-only">{kitText("chat_action_before")}</span>
										<del class="text-muted-foreground max-w-full min-w-0 wrap-anywhere whitespace-pre-wrap">{@render words(change.before)}</del>
										<ArrowRight class="text-muted-foreground size-3.5 shrink-0" aria-hidden="true" />
										<span class="sr-only">{kitText("chat_action_after")}</span>
									{/if}
									{#if change.after}
										<ins class="max-w-full min-w-0 font-medium wrap-anywhere whitespace-pre-wrap no-underline">{@render words(change.after)}</ins>
									{:else}
										<span data-nothing class="text-muted-foreground italic">{kitText("chat_action_none")}</span>
									{/if}
								</dd>
							</div>
						{/each}
					</dl>
				</div>
			{/if}
		{/if}

		{#if waiting}
			{#if record.passkey && !review}
				<p data-slot="chat-action-passkey" class="flex items-start gap-2.5 font-medium">
					<KeyRound class="text-warning mt-0.5 size-4 shrink-0" aria-hidden="true" />{kitText("chat_action_passkey")}
				</p>
			{/if}
			{#if shown.error}<Notice tone="error" text={kitText(ERROR[shown.error])} />{/if}
			{#if review && !page}
				<Notice tone="error" text={kitText("chat_action_review_refused")} />
			{:else if review}
				<div class="flex max-sm:flex-col max-sm:*:w-full">
					<Button data-action="review" href={page} target="_blank" rel="noopener" aria-describedby="{uid}-time">
						{kitText("chat_action_review")}<ExternalLink aria-hidden="true" />
					</Button>
				</div>
			{:else}
				<div class="flex gap-2 max-sm:flex-col max-sm:*:w-full">
					<Button data-action="confirm" disabled={!undecided || !ready} onclick={() => decide(actions.confirm)}>
						{kitText(record.passkey ? "chat_action_confirm_passkey" : "chat_action_confirm")}
					</Button>
					<Button data-action="cancel" variant="outline" disabled={!undecided} onclick={() => decide(actions.cancel)}>{kitText("cancel")}</Button>
				</div>
			{/if}
			{#if shown.step === "asking"}
				<AgentProgress action={record.progress} idle={kitText("chat_action_running")} {since} />
			{:else}
				<p id="{uid}-time" data-slot="chat-action-time" class="text-muted-foreground text-xs tabular-nums">
					{#if review}{#if page}{kitText("chat_action_review_waiting")}{/if}{:else if !shown.unsure}{kitText("chat_action_waiting")}{/if}
					{#if ends !== undefined}{kitText("chat_action_ends", { time: countdown(ends - now) })}{/if}
				</p>
			{/if}
			{#if record.detail}
				<p data-slot="chat-action-detail" class="text-muted-foreground border-l-2 pl-3 text-xs wrap-anywhere whitespace-pre-wrap">{@render words(record.detail)}</p>
			{/if}
		{:else if stage === "running"}
			<AgentProgress action={record.progress} idle={kitText("chat_action_running")} {since} />
		{:else if ending}
			<p class="text-muted-foreground">{ending}</p>
		{:else if record.result || record.resultText}
			<div data-slot="chat-action-result" class="flex flex-col gap-1 border-t pt-3">
				{#if record.result}<p class="font-semibold wrap-anywhere">{@render words(record.result)}</p>{/if}
				{#if record.resultText}<p class="text-muted-foreground wrap-anywhere whitespace-pre-wrap">{@render words(record.resultText)}</p>{/if}
			</div>
		{/if}

		{#if (stage === "failed" || stage === "expired") && shown.newest && actions.canAskAgain}
			<div>
				<Button
					data-action="again"
					variant="outline"
					size="sm"
					disabled={actions.session.busy || actions.session.restingUntil !== undefined}
					onclick={() => actions.again(record.id)}>{kitText("chat_action_again")}</Button
				>
			</div>
		{/if}
	</section>
{/if}
