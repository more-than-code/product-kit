<script lang="ts">
	import type { Snippet } from "svelte";
	import type { Attachment } from "svelte/attachments";
	import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
	import * as Alert from "../alert/index.js";
	import { Button } from "../button/index.js";
	import * as Card from "../card/index.js";
	import ApprovalLevel from "../approval/approval-level.svelte";
	import ApprovalStory from "../approval/approval-story.svelte";
	import ApprovalTouches from "../approval/approval-touches.svelte";
	import ApprovalViewToggle from "../approval/approval-view-toggle.svelte";
	import ApprovalWho, { type Who } from "../approval/approval-who.svelte";
	import type { ApprovalImpact } from "../approval/impact.js";
	import type { Story } from "../approval/story.js";
	import { COMPACT_BUTTONS, setApprovalView } from "../approval/view.svelte.js";
	import { Notice } from "../notice/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The card an agent's OAuth consent page shows: who is asking,
	 * the warning for an app that named itself, who the answer is for and in what role, where the
	 * browser goes next, the product's grant choices, why Allow is off, an error, then Allow and Deny.
	 *
	 * It opens compact, with a row above the buttons that shows everything (README, "Compact by default").
	 *
	 * The card is always a form around the choices and the buttons. In callback mode (`onallow`,
	 * `ondeny`) submit is prevented and the callbacks run. In form mode (`allowAction`,
	 * `denyAction`) the buttons post the form to those actions, without JavaScript too; with it,
	 * submit sets `busy`. Loading the request, posting the decision and following the redirect stay
	 * in the product (`consentRedirect` checks the address).
	 */
	let {
		title,
		headingId,
		lead,
		unverified,
		unverifiedTitle,
		unverifiedHint,
		returnsTo,
		returnsToLabel,
		who,
		impact,
		story,
		children,
		problem,
		error,
		busy = $bindable(false),
		allowLabel,
		denyLabel,
		onallow,
		ondeny,
		allowAction,
		denyAction,
		attach,
		class: className,
	}: {
		title: string;
		/** The `h1`'s id, for the product's own `aria-labelledby`. */
		headingId?: string;
		lead?: Snippet;
		/** Shows the warning. Required, so each product decides in code. */
		unverified: boolean;
		unverifiedTitle?: string;
		unverifiedHint?: string;
		/** The host or URI as the API gave it. */
		returnsTo: string;
		returnsToLabel?: string;
		/** Who it is for, who it affects and in what role the person decides; it follows what is picked on the card. */
		who: Who;
		/** How serious it is and what it touches, from the product's own rule; it follows what is picked on the card. */
		impact: ApprovalImpact;
		/** What was asked, what waits for this decision and what follows; only where something does. */
		story?: Story;
		/** The product's grant choices. */
		children?: Snippet;
		/** Why Allow is off: non-empty disables Allow and describes it. */
		problem?: string;
		/** A refused or failed decision. */
		error?: string;
		busy?: boolean;
		allowLabel?: string;
		denyLabel?: string;
		onallow?: () => void;
		ondeny?: () => void;
		allowAction?: string;
		denyAction?: string;
		attach?: Attachment<HTMLFormElement>;
		class?: string;
	} = $props();

	const uid = $props.id();
	const view = setApprovalView(() => ({ severity: impact.severity, waits: true }));
	const titleId = $derived(headingId ?? `${uid}-title`);
	const problemId = `${uid}-problem`;
	const formMode = $derived(allowAction !== undefined || denyAction !== undefined);

	function submit(event: SubmitEvent) {
		const which = (event.submitter as HTMLElement | null)?.dataset.consent;
		if (formMode) {
			// A product's enhancer may prevent the page post and send it itself; it resets `busy`
			// when the answer is an error.
			busy = true;
			return;
		}
		event.preventDefault();
		if (busy) return;
		if (which === "deny") ondeny?.();
		else if (which === "allow" && !problem) onallow?.();
	}

	// Implicit submission (Enter in a field) presses the first button, Allow, which is disabled
	// while there is a problem, so the browser submits nothing then.
	const noop: Attachment<HTMLFormElement> = () => {};
</script>

<Card.Root data-slot="consent-card" class={cn("w-full", className)}>
	<form method="POST" class="contents" onsubmit={submit} {@attach attach ?? noop}>
		<Card.Header>
			<Card.Title><h1 id={titleId} class={cn("font-bold break-words", view.compact ? "text-[1.375rem] leading-7" : "text-2xl")}>{title}</h1></Card.Title>
			{#if lead}<Card.Description>{@render lead()}</Card.Description>{/if}
		</Card.Header>
		<Card.Content class={cn("flex flex-col", view.compact ? "gap-3" : "gap-5")}>
			<ApprovalLevel {impact} />
			{#if unverified}
				<Alert.Root data-slot="consent-unverified" class="border-warning/40">
					<TriangleAlert class="text-warning" />
					<Alert.Title>{unverifiedTitle ?? kitText("unverified_app")}</Alert.Title>
					<Alert.Description>{unverifiedHint ?? kitText("consent_unverified_hint")}</Alert.Description>
				</Alert.Root>
			{/if}
			<ApprovalWho {who} />
			<ApprovalTouches {impact} />
			{#if story}<ApprovalStory {story} status="pending" />{/if}
			<dl class="flex flex-col gap-3 text-sm">
				<div>
					<dt class="text-muted-foreground">{returnsToLabel ?? kitText("consent_returns_to")}</dt>
					<dd data-slot="consent-returns-to" class="font-mono break-all">{returnsTo}</dd>
				</div>
			</dl>
			{@render children?.()}
			<ApprovalViewToggle {view} />
			{#if error}<Notice tone="error" text={error} />{/if}
			<div class={cn("flex gap-2", view.compact ? COMPACT_BUTTONS : "max-sm:flex-col max-sm:*:w-full")}>
				<Button
					type="submit"
					data-consent="allow"
					formaction={allowAction}
					disabled={busy || !!problem}
					aria-describedby={problem ? problemId : undefined}>{allowLabel ?? kitText("allow")}</Button
				>
				<Button type="submit" data-consent="deny" variant="outline" formaction={denyAction} formnovalidate disabled={busy}
					>{denyLabel ?? kitText("deny")}</Button
				>
			</div>
			<p id={problemId} data-slot="consent-problem" class="text-xs text-muted-foreground empty:hidden" role="status">{problem ?? ""}</p>
		</Card.Content>
	</form>
</Card.Root>
