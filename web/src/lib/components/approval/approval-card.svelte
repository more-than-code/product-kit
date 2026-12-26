<script lang="ts" module>
	/** The same words as `server/approval`'s `Status`. */
	export type ApprovalStatus = "pending" | "approved" | "declined" | "failed" | "expired";
</script>

<script lang="ts">
	import type { Snippet } from "svelte";
	import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
	import * as Alert from "../alert/index.js";
	import { Button } from "../button/index.js";
	import * as Card from "../card/index.js";
	import { Input } from "../input/index.js";
	import { Label } from "../label/index.js";
	import { Notice } from "../notice/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import ApprovalLevel from "./approval-level.svelte";
	import ApprovalStory from "./approval-story.svelte";
	import ApprovalTouches from "./approval-touches.svelte";
	import ApprovalWho, { type Who } from "./approval-who.svelte";
	import type { ApprovalImpact } from "./impact.js";
	import type { Story } from "./story.js";

	/**
	 * The card of a page where a person approves one thing, such as a change an assistant asked for
	 * (Briefed's) or a skill for the catalog (Skill Forge's): who asks for what, who the approval is for,
	 * whether it is still waiting, the change itself, then Approve and Decline. The page stands alone, with
	 * nothing of the app around it (README, "Approve pages"). Every string is shown as text, never as HTML
	 * or Markdown, because an assistant may have written it.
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
		note = $bindable(),
		noteLabel,
		noteMaxLength,
		hint,
		after,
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
		statusText: string;
		/** Who it is for, who it affects and in what role the person approves. Shown while it waits. */
		who: Who;
		/** How serious it is and what it touches, from the product's own rule. Shown while it waits. */
		impact?: ApprovalImpact;
		/** What was asked, what waits for this decision and what follows. It stays after the decision, in its new state. */
		story?: Story;
		/** Shows the warning. Required, so each product decides in code. */
		unverified: boolean;
		unverifiedTitle?: string;
		unverifiedHint?: string;
		/** The change itself, shown while it waits. */
		children?: Snippet;
		/** Bind a string to show a one-line note field above the buttons; the product sends it with the decision. */
		note?: string;
		/** Default "Note (optional)". */
		noteLabel?: string;
		noteMaxLength?: number;
		/** What approving does, above the buttons: no confirm dialog follows. */
		hint?: string;
		/** Shown once the change no longer waits, such as a link to the saved record. */
		after?: Snippet;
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
	let heading: HTMLElement;
	let pressed: HTMLElement | null = null;

	function decide(event: MouseEvent, run?: () => void) {
		if (busy) return;
		pressed = event.currentTarget as HTMLElement;
		run?.();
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

<Card.Root data-slot="approval-card" data-status={status} class={cn("w-full", className)}>
	<Card.Header>
		<Card.Title>
			<svelte:element
				this={level === 2 ? "h2" : "h1"}
				bind:this={heading}
				tabindex="-1"
				id={headingId ?? `${uid}-title`}
				class={cn("min-w-0 wrap-anywhere outline-none", level === 2 ? "text-base font-semibold" : "text-2xl font-bold")}>{title}</svelte:element
			>
		</Card.Title>
		{#if meta}<Card.Description data-slot="approval-meta">{meta}</Card.Description>{/if}
	</Card.Header>
	<Card.Content class="flex flex-col gap-4">
		{#if pending && impact}<ApprovalLevel {impact} />{/if}
		{#if unverified}
			<Alert.Root data-slot="approval-unverified" class="border-warning/40">
				<TriangleAlert class="text-warning" />
				<Alert.Title>{unverifiedTitle ?? kitText("unverified_app")}</Alert.Title>
				<Alert.Description>{unverifiedHint ?? kitText("approve_unverified_hint")}</Alert.Description>
			</Alert.Root>
		{/if}
		{#if pending}
			<ApprovalWho {who} />
			{#if impact}<ApprovalTouches {impact} />{/if}
		{/if}
		{#if story}<ApprovalStory {story} {status} />{/if}
		<p data-slot="approval-status" role="status" class="text-sm wrap-anywhere">{statusText}</p>
		{#if pending}
			{@render children?.()}
		{:else}
			{@render after?.()}
		{/if}
		{#if pending && note !== undefined}
			<div class="grid gap-1.5">
				<Label for="{uid}-note">{noteLabel ?? kitText("note_optional")}</Label>
				<Input id="{uid}-note" data-approval="note" bind:value={note} maxlength={noteMaxLength} disabled={busy} autocomplete="off" class="max-sm:h-11" />
			</div>
		{/if}
		{#if error}<Notice tone="error" text={error} />{/if}
		{#if pending}
			<div class="flex flex-col gap-3">
				{#if hint}<p id="{uid}-hint" data-slot="approval-hint" class="text-xs text-muted-foreground wrap-anywhere">{hint}</p>{/if}
				<div class="flex flex-col gap-2 sm:flex-row">
					<Button
						data-approval="approve"
						class="w-full sm:w-auto"
						disabled={busy}
						aria-busy={busy}
						aria-describedby={hint ? `${uid}-hint` : undefined}
						onclick={(event: MouseEvent) => decide(event, onapprove)}>{approveLabel ?? kitText("approve")}</Button
					>
					<Button
						data-approval="decline"
						variant="outline"
						class="w-full sm:w-auto"
						disabled={busy}
						onclick={(event: MouseEvent) => decide(event, ondecline)}>{declineLabel ?? kitText("decline")}</Button
					>
				</div>
			</div>
		{/if}
	</Card.Content>
</Card.Root>
