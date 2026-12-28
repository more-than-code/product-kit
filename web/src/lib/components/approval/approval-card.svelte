<script lang="ts" module>
	/** The same words as `server/approval`'s `Status`. */
	export type ApprovalStatus = "pending" | "approved" | "declined" | "failed" | "expired";
</script>

<script lang="ts">
	import { tick, type Snippet } from "svelte";
	import { SvelteSet } from "svelte/reactivity";
	import ChevronRight from "@lucide/svelte/icons/chevron-right";
	import FileDiff from "@lucide/svelte/icons/file-diff";
	import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
	import * as Alert from "../alert/index.js";
	import { Button } from "../button/index.js";
	import * as Card from "../card/index.js";
	import { Input } from "../input/index.js";
	import { Label } from "../label/index.js";
	import { Notice } from "../notice/index.js";
	import { TextDiff } from "../text-diff/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import ApprovalLevel from "./approval-level.svelte";
	import ApprovalStory from "./approval-story.svelte";
	import ApprovalTouches from "./approval-touches.svelte";
	import ApprovalViewToggle from "./approval-view-toggle.svelte";
	import ApprovalWho, { type Who } from "./approval-who.svelte";
	import { recordHref } from "./href.js";
	import type { ApprovalImpact } from "./impact.js";
	import type { Story } from "./story.js";
	import { textChange, type ApprovalText } from "./texts.js";
	import { COMPACT_BUTTONS, setApprovalView } from "./view.svelte.js";

	/**
	 * The card of a page where a person approves one thing, such as a change an assistant asked for
	 * or a new entry in a public catalog: who asks for what, who the approval is for,
	 * whether it is still waiting, the change itself, then Approve and Decline. The page stands alone, with
	 * nothing of the app around it (README, "Approve pages"). Every string is shown as text, never as HTML
	 * or Markdown, because an assistant may have written it.
	 *
	 * While it waits it opens compact, with a row above the buttons that shows everything (README, "Compact
	 * by default").
	 *
	 * A long text (`texts`) starts closed, as a row above the buttons that says how much changed and that the
	 * person has not opened it. It opens under the buttons, which then stay at the top while they read.
	 *
	 * Loading the change, posting the decision and wording the outcome stay in the product: after a
	 * decision it sets `status` and `statusText`, and the status line announces it.
	 */
	let {
		title,
		headingId,
		level = 1,
		meta,
		status,
		statusText,
		who,
		impact,
		story,
		unverified,
		unverifiedTitle,
		unverifiedHint,
		children,
		texts = [],
		note = $bindable(),
		noteLabel,
		noteMaxLength,
		hint,
		after,
		choices,
		error,
		busy = $bindable(false),
		approveLabel,
		declineLabel,
		onapprove,
		ondecline,
		class: className,
	}: {
		/** The product's sentence: who asks to do what. */
		title: string;
		headingId?: string;
		level?: 1 | 2;
		/** One muted line: when it was asked, how long it waits. */
		meta?: string;
		status: ApprovalStatus;
		/** While the change waits, the compact view reads it to screen readers only: put a warning in `hint`. */
		statusText: string;
		/** Who it is for, who it affects and in what role the person approves. Shown while it waits. */
		who: Who;
		/** How serious it is and what it touches, from the product's own rule. Shown while it waits. */
		impact: ApprovalImpact;
		/** What was asked, what waits for this decision and what follows. It stays after the decision, in its new state. */
		story?: Story;
		/** Shows the warning. Required, so each product decides in code. */
		unverified: boolean;
		unverifiedTitle?: string;
		unverifiedHint?: string;
		/** The change itself, shown while it waits. */
		children?: Snippet;
		/** The texts of more than one line that the change sets, compared with what is there now. Shown while it waits. */
		texts?: ApprovalText[];
		/** Bind a string to show a one-line note field above the buttons; the product sends it with the decision. */
		note?: string;
		/** Default "Note (optional)". */
		noteLabel?: string;
		noteMaxLength?: number;
		/** What approving does, above the buttons: no confirm dialog follows. */
		hint?: string;
		/** Shown once the change no longer waits, such as a link to the saved record. */
		after?: Snippet;
		/**
		 * One line once it is approved, for a kind of change the person may let this app save without asking:
		 * `text` ("Don't want to be asked for Library notes from Claude?") and a link to the app's
		 * `ApprovalChoices` in Settings. `href` is a path on this site or an `https:` address, else no line.
		 */
		choices?: { text: string; href: string; label?: string };
		/** A decision that could not be sent. */
		error?: string;
		busy?: boolean;
		approveLabel?: string;
		/** "Refuse" where the product says so. */
		declineLabel?: string;
		onapprove?: () => void;
		ondecline?: () => void;
		class?: string;
	} = $props();

	const uid = $props.id();
	const pending = $derived(status === "pending");
	const view = setApprovalView(() => ({ severity: impact.severity, waits: pending }));
	const choicesHref = $derived(status === "approved" ? recordHref(choices?.href) : undefined);
	// A text is known by what it says: when the change is read again with another text, that one is unread.
	const shown = $derived(
		pending ? texts.map((text) => ({ ...text, ...textChange(text), id: JSON.stringify([text.key, text.before ?? null, text.after]) })) : [],
	);
	const long = $derived(shown.some((text) => text.long));
	const open = new SvelteSet<string>();
	const seen = new SvelteSet<string>();
	const reading = $derived(shown.some((text) => text.long && open.has(text.id)));
	let heading: HTMLElement;
	let buttons = $state<HTMLElement>();
	let pressed: HTMLElement | null = null;

	function decide(event: MouseEvent, run?: () => void) {
		if (busy) return;
		pressed = event.currentTarget as HTMLElement;
		run?.();
	}

	async function toggle(id: string, element: string) {
		if (open.delete(id)) return;
		open.add(id);
		seen.add(id);
		await tick();
		const text = document.getElementById(element);
		// Only when it opened out of sight: on a phone, or under another open text.
		if (!text || text.getBoundingClientRect().top <= window.innerHeight * 0.75) return;
		text.style.scrollMarginTop = `${(buttons?.offsetHeight ?? 0) + 12}px`; // under the buttons, taller with an error
		text.scrollIntoView({ block: "start" });
	}

	// A disabled or removed button drops the focus to the page. Once the product has its answer, give
	// it back: to the button when the change still waits, else to the heading (the status line announces
	// itself; focused, it would be read twice). Focus the person moved elsewhere is left alone.
	$effect(() => {
		const waits = pending;
		if (busy || !pressed) return;
		const active = document.activeElement;
		if (!active || active === document.body) (waits ? pressed : heading).focus();
		if (!waits) pressed = null;
	});
</script>

{#snippet diff(text: ApprovalText)}
	<TextDiff before={text.before ?? ""} after={text.after} label={text.label} words class="font-sans text-base leading-7" />
{/snippet}

<!-- The buttons stay at the top only in a card that does not cut off what is outside it. -->
<Card.Root data-slot="approval-card" data-status={status} class={cn("w-full", long && "overflow-visible", className)}>
	<Card.Header>
		<Card.Title>
			<svelte:element
				this={level === 2 ? "h2" : "h1"}
				bind:this={heading}
				tabindex="-1"
				id={headingId ?? `${uid}-title`}
				class={cn("min-w-0 wrap-anywhere outline-none", level === 2 ? "text-base font-semibold" : cn("font-bold", view.compact ? "text-[1.375rem] leading-7" : "text-2xl"))}>{title}</svelte:element
			>
		</Card.Title>
		{#if meta}<Card.Description data-slot="approval-meta">{meta}</Card.Description>{/if}
	</Card.Header>
	<Card.Content class={cn("flex flex-col", view.compact ? "gap-3" : "gap-4")}>
		{#if pending}<ApprovalLevel {impact} />{/if}
		{#if unverified}
			<Alert.Root data-slot="approval-unverified" class="border-warning/40">
				<TriangleAlert class="text-warning" />
				<Alert.Title>{unverifiedTitle ?? kitText("unverified_app")}</Alert.Title>
				<Alert.Description>{unverifiedHint ?? kitText("approve_unverified_hint")}</Alert.Description>
			</Alert.Root>
		{/if}
		{#if pending}
			<ApprovalWho {who} />
			<ApprovalTouches {impact} />
		{/if}
		{#if story}<ApprovalStory {story} {status} />{/if}
		<p data-slot="approval-status" role="status" class={view.compact ? "sr-only" : "text-sm wrap-anywhere"}>{statusText}</p>
		{#if pending}
			{@render children?.()}
			{#each shown as text, i (text.key)}
				{#if text.long}
					<button
						type="button"
						data-slot="approval-text-row"
						aria-expanded={open.has(text.id)}
						aria-controls={open.has(text.id) ? `${uid}-text-${i}` : undefined}
						class="flex w-full items-center gap-3 rounded-lg border p-3 text-left hover:bg-muted/50 focus-visible:outline-2 focus-visible:outline-ring"
						onclick={() => toggle(text.id, `${uid}-text-${i}`)}
					>
						<FileDiff class="size-5 shrink-0 text-muted-foreground" aria-hidden="true" />
						<span class="flex min-w-0 flex-1 flex-col gap-1 sm:flex-row sm:items-center sm:gap-3">
							<span class="min-w-0 flex-1 wrap-anywhere">
								<span class="block font-semibold">{text.label}</span>
								<span class="flex flex-wrap gap-x-3">
									{#if text.added}<span class="text-success">{kitText("approval_text_added", { count: text.added })}</span>{/if}
									{#if text.removed}<span class="text-destructive">{kitText("approval_text_removed", { count: text.removed })}</span>{/if}
								</span>
								{#if !seen.has(text.id)}<span data-slot="approval-text-unread" class="block text-muted-foreground">{kitText("approval_text_unread")}</span>{/if}
							</span>
							<span class="flex shrink-0 items-center gap-1 font-medium">
								{kitText(open.has(text.id) ? "approval_text_hide" : "approval_text_show")}
								<ChevronRight class={cn("size-4", open.has(text.id) && "rotate-90")} aria-hidden="true" />
							</span>
						</span>
					</button>
				{:else}
					<div data-slot="approval-text" class="min-w-0">
						<p class="mb-1 text-xs text-muted-foreground wrap-anywhere">{text.label}</p>
						{@render diff(text)}
					</div>
				{/if}
			{/each}
			<ApprovalViewToggle {view} />
		{:else}
			{@render after?.()}
			{#if choices && choicesHref}
				<p data-slot="approval-choices-link" class="text-sm text-muted-foreground wrap-anywhere">
					{choices.text}
					<a href={choicesHref} class="text-foreground underline underline-offset-3 max-sm:inline-flex max-sm:min-h-11 max-sm:items-center">{choices.label ?? kitText("approval_choices_change")}</a>
				</p>
			{/if}
		{/if}
		{#if pending && note !== undefined}
			<div class="grid gap-1.5">
				<Label for="{uid}-note">{noteLabel ?? kitText("note_optional")}</Label>
				<Input id="{uid}-note" data-approval="note" bind:value={note} maxlength={noteMaxLength} disabled={busy} autocomplete="off" class="max-sm:h-11" />
			</div>
		{/if}
		{#if error && !reading}<Notice tone="error" text={error} />{/if}
		{#if pending}
			{#if hint}<p id="{uid}-hint" data-slot="approval-hint" class="-mb-1 text-xs text-muted-foreground wrap-anywhere">{hint}</p>{/if}
			<div
				data-decision
				bind:this={buttons}
				class={cn(
					"flex flex-col gap-3",
					reading && "sticky top-0 z-10 -mx-(--card-spacing) border-y bg-card px-(--card-spacing) py-3",
				)}
			>
				<!-- With the buttons while a text is open: above them it would be out of sight. -->
				{#if error && reading}<Notice tone="error" text={error} />{/if}
				<div class={cn("flex gap-2", view.compact ? COMPACT_BUTTONS : long ? "flex-wrap max-sm:*:flex-1" : "max-sm:flex-col max-sm:*:w-full")}>
					<Button
						data-approval="approve"
						disabled={busy}
						aria-busy={busy}
						aria-describedby={hint ? `${uid}-hint` : undefined}
						onclick={(event: MouseEvent) => decide(event, onapprove)}>{approveLabel ?? kitText("approve")}</Button
					>
					<Button
						data-approval="decline"
						variant="outline"
						disabled={busy}
						onclick={(event: MouseEvent) => decide(event, ondecline)}>{declineLabel ?? kitText("decline")}</Button
					>
				</div>
			</div>
			{#each shown as text, i (text.key)}
				{#if text.long && open.has(text.id)}
					<div id="{uid}-text-{i}" data-slot="approval-text" class="min-w-0 [&_button]:scroll-mt-20">
						<p class="mb-1 font-semibold wrap-anywhere">{text.label}</p>
						{@render diff(text)}
					</div>
				{/if}
			{/each}
		{/if}
	</Card.Content>
</Card.Root>
