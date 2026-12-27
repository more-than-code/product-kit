import type { ApprovalSwitch } from "./approval-switches.svelte";

/**
 * The kinds the person set to save without asking, among those shown with a switch. It is what a form
 * posts under `name`, and what a product that posts JSON sends: `server/approval`'s `ParseChoices`
 * reads this list, so a kind that gets lost on the way asks.
 */
export const withoutAsking = (items: ApprovalSwitch[], values: Record<string, boolean>): string[] =>
	items.filter((item) => !item.locked && values[item.kind] === false).map((item) => item.kind);
