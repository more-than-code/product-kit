import { getContext, setContext } from "svelte";
import { shownSeverity, type ApprovalSeverity } from "./impact.js";

const CONTEXT = Symbol("approval-view");
/** One key for every approval page of a product: the choice is the person's, not the page's. */
const KEY = "product-kit.approval-view";

/** The buttons beside each other, the first one wider; under each other when their words need it. */
export const COMPACT_BUTTONS = "flex-wrap *:first:grow-2 *:last:grow";

/** How much of a waiting decision is shown. The parts read it from the card or `ApprovalView` around them. */
export type ApprovalViewState = {
	/** Only what the person needs to decide. */
	readonly compact: boolean;
	/** A high decision keeps the sentence about how long it lasts. */
	readonly high: boolean;
	/** A `SaveCard`: the person saves, they do not approve. */
	readonly saving: boolean;
	/** Opens or closes the full view, and keeps the choice on this device. */
	toggle(): void;
};

function savedFull(): boolean {
	try {
		return typeof localStorage !== "undefined" && localStorage.getItem(KEY) === "full";
	} catch {
		return false; // Storage turned off: the choice lasts for this page only.
	}
}

/** Call it while the card or the wrapper is made. Without `waits` the decision is made and everything shows. */
export function setApprovalView(now: () => { severity: ApprovalSeverity; waits: boolean; saving?: boolean }): ApprovalViewState {
	let full = $state(savedFull());
	return setContext<ApprovalViewState>(CONTEXT, {
		get compact() {
			return !full && now().waits;
		},
		get high() {
			return shownSeverity(now().severity) === "high";
		},
		get saving() {
			return now().saving ?? false;
		},
		toggle() {
			full = !full;
			try {
				if (full) localStorage.setItem(KEY, "full");
				else localStorage.removeItem(KEY);
			} catch {
				// Full or refused: the choice still applies to this page.
			}
		},
	});
}

/** The view around a part; none for a part that stands alone, which then shows everything. */
export const getApprovalView = () => getContext<ApprovalViewState | undefined>(CONTEXT);
