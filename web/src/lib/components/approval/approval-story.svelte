<script lang="ts">
	import Check from "@lucide/svelte/icons/check";
	import ChevronDown from "@lucide/svelte/icons/chevron-down";
	import CircleHelp from "@lucide/svelte/icons/circle-help";
	import Lock from "@lucide/svelte/icons/lock";
	import Minus from "@lucide/svelte/icons/minus";
	import X from "@lucide/svelte/icons/x";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import VisibleText from "../text-diff/visible-text.svelte";
	import type { ApprovalStatus } from "./approval-card.svelte";
	import { getApprovalView } from "./view.svelte.js";
	import { storySteps, type Story, type StoryMark } from "./story.js";

	/**
	 * The whole story as a small flow (README, "Approve pages"): who asked, the decision that everything
	 * waits for, what it makes possible, and what the agent says comes next, which is dashed and set apart
	 * because nobody checked it. Downwards on a phone, in one row where there is room. It draws nothing
	 * when the decision is the whole story, nor in the compact view. `ApprovalCard` and `ConsentCard` draw it from their `story`.
	 */
	let { story, status, class: className }: { story: Story; status: ApprovalStatus; class?: string } = $props();

	const uid = $props.id();
	const view = getApprovalView();
	const steps = $derived(storySteps(story, status));
	const claimed = $derived(steps.some((step) => step.key === "claim"));
	const name = $derived(story.by ?? kitText("approval_claim_agent"));

	const ICONS = { done: Check, locked: Lock, stopped: X, impossible: Minus, open: CircleHelp };
	const LOOK: Record<StoryMark, string> = {
		done: "bg-muted text-foreground",
		waiting: "border-primary bg-primary text-primary-foreground text-sm font-semibold",
		locked: "text-muted-foreground",
		stopped: "border-destructive text-destructive",
		impossible: "text-muted-foreground",
		open: "text-muted-foreground",
	};
</script>

{#if steps.length && !view?.compact}
	<div data-slot="approval-story" data-status={status} class={cn("@container/story flex flex-col gap-2 text-sm", className)}>
		<p id="{uid}-title" class="font-medium">{kitText("approval_story")}</p>
		<ol aria-labelledby="{uid}-title" class="flex flex-col @md/story:flex-row">
			{#each steps as step, i (step.key)}
				{@const claim = step.key === "claim"}
				{@const dim = step.mark === "locked" || step.mark === "impossible" || claim}
				<li
					data-step={step.key}
					data-mark={step.mark}
					aria-current={step.mark === "waiting" ? "step" : undefined}
					class="flex min-w-0 flex-col @md/story:flex-1 @md/story:flex-row"
				>
					{#if i > 0}
						<span aria-hidden="true" class="flex w-8 shrink-0 justify-center py-0.5 text-muted-foreground @md/story:w-4 @md/story:py-2">
							<ChevronDown class="size-4 @md/story:-rotate-90" />
						</span>
					{/if}
					<div
						class={cn(
							"flex min-w-0 flex-1 items-start gap-3 @md/story:flex-col @md/story:items-center @md/story:gap-1.5 @md/story:text-center",
							claim && "border-l-4 border-border pl-3 @md/story:ml-1 @md/story:pl-2",
						)}
					>
						<span aria-hidden="true" class={cn("flex size-8 shrink-0 items-center justify-center rounded-full border", LOOK[step.mark], claim && "border-dashed border-current")}>
							{#if step.mark === "waiting"}{i + 1}{:else}{@const Icon = ICONS[step.mark]}<Icon class="size-4" />{/if}
						</span>
						<div class={cn("min-w-0 wrap-anywhere @md/story:max-w-full", dim && "text-muted-foreground")}>
							<p class={cn("text-xs", step.mark === "waiting" ? "font-semibold" : "font-medium", claim && "italic")}>
								<VisibleText text={claim ? kitText("approval_story_claim", { name }) : kitText(`approval_story_${step.word as Exclude<typeof step.word, "claim">}`)} />
							</p>
							{#if claim}
								<p><q class="italic before:content-none after:content-none"><bdi><VisibleText text={kitText("approval_story_quote", { text: step.text })} /></bdi></q>{#if status === "approved" && story.claimHint}{" "}{story.claimHint}{/if}</p>
							{:else}
								<p class={cn(step.mark === "waiting" && "font-semibold")}><VisibleText text={step.text} /></p>
							{/if}
						</div>
					</div>
				</li>
			{/each}
		</ol>
		{#if status === "pending" || claimed}
			<p data-slot="approval-story-hint" class="text-xs text-muted-foreground wrap-anywhere">
				{#if status === "pending"}{kitText("approval_story_blocks")}{/if}
				{#if claimed}<VisibleText text={kitText("approval_story_unchecked", { name })} />{/if}
			</p>
		{/if}
	</div>
{/if}
