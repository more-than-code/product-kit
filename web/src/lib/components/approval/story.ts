import type { ApprovalStatus } from "./approval-card.svelte";

/**
 * The order things happen in, in a few words each, for the status the request is in now. The product
 * works it out from the stored request; only `claim` is somebody else's words.
 */
export type Story = {
	/** Who asked, and when: "An agent asked, 6 min ago". */
	asked: string;
	/** What the decision does, or did: "1 permission", then "You approved 1 permission" or "Nothing changed". */
	act: string;
	/** What approving makes possible: "The project can deploy here". Leave it out when nothing follows. */
	next?: string | null;
	/** What the agent says it will do then: its note. Shown as a quotation, cut short. */
	claim?: string | null;
	/** Who wrote `claim`, as it reads inside a sentence. Default "the agent". */
	by?: string;
	/** The product's own words after the quotation, once approved: "Deploybot starts nothing by itself." */
	claimHint?: string;
};

/** What a step shows. Each has a shape and a word of its own. */
export type StoryMark = "done" | "waiting" | "locked" | "stopped" | "impossible" | "open";
export type StoryWord = "done" | "waiting" | "locked" | "possible" | "declined" | "expired" | "failed" | "impossible" | "claim";
export type StoryStep = { key: "asked" | "act" | "next" | "claim"; mark: StoryMark; word: StoryWord; text: string };

const MAX_CLAIM = 80;

/** The claim on one line, cut short: the whole of it stands in `ApprovalClaim`. */
export function shortClaim(claim: string): string {
	const letters = Array.from(claim.trim().replace(/\s+/g, " "));
	return letters.length > MAX_CLAIM ? `${letters.slice(0, MAX_CLAIM - 1).join("").trimEnd()}…` : letters.join("");
}

/**
 * The steps to draw, in their one order. None when the decision is the whole story. Only `approved`
 * ticks the decision: a status this release does not know shows as failed.
 */
export function storySteps(story: Story, status: ApprovalStatus): StoryStep[] {
	const next = story.next?.trim();
	const claim = shortClaim(story.claim ?? "");
	if (!next && !claim) return [];

	const pending = status === "pending";
	const approved = status === "approved";
	const refused = status === "declined" || status === "expired";
	const steps: StoryStep[] = [
		{ key: "asked", mark: "done", word: "done", text: story.asked },
		pending
			? { key: "act", mark: "waiting", word: "waiting", text: story.act }
			: { key: "act", mark: approved ? "done" : "stopped", word: approved ? "done" : refused ? status : "failed", text: story.act },
	];
	// After a failure the kit cannot tell what became possible, so it says nothing about it.
	if (next && (pending || approved || refused))
		steps.push({ key: "next", mark: pending ? "locked" : approved ? "done" : "impossible", word: pending ? "locked" : approved ? "possible" : "impossible", text: next });
	if (claim && (pending || approved)) steps.push({ key: "claim", mark: pending ? "locked" : "open", word: "claim", text: claim });
	return steps;
}
