import type { Component } from "svelte";

/** One item of a row's ⋯ menu, or a separator line. */
export type RowMenuItem =
	| {
			/** Stable key for tests and `data-menu-key`; defaults to the label. */
			key?: string;
			label: string;
			icon?: Component;
			/** Runs after the menu (or the phone sheet) has closed, so a dialog it opens keeps focus. */
			onselect?: () => void;
			/** A real link instead of an action. */
			href?: string;
			/** With `href`: open the link in a new tab (`target="_blank"`, `rel="noopener"`). */
			newTab?: boolean;
			destructive?: boolean;
			/** Why it cannot run now: the item is disabled and says so. */
			disabledReason?: string | null;
			/** Shown only below 640 px, where the row's own icon buttons are hidden. */
			phoneOnly?: boolean;
	  }
	| "separator";

export type RowMenuAction = Exclude<RowMenuItem, "separator">;

/** The ⋯ button shows from 640 px up only when some item is not phone-only. */
export function menuOnWide(items: readonly RowMenuItem[]): boolean {
	return items.some((item) => item !== "separator" && !item.phoneOnly);
}

/**
 * An item's text in the phone sheet, whose title names the row: "Deploy api" under the title "api"
 * reads "Deploy". `subjects` are the names to drop from the end, tried in order.
 */
export function sheetItemLabel(label: string, subjects: readonly string[]): string {
	for (const subject of subjects) {
		if (subject !== "" && label.endsWith(` ${subject}`)) return label.slice(0, -subject.length - 1);
	}
	return label;
}

/** An item's accessible name: its full label and, when it is blocked, why. */
export function itemName(item: RowMenuAction): string {
	return item.disabledReason ? `${item.label}. ${item.disabledReason}` : item.label;
}

/** A link item's `target` and `rel`: a new tab only when it asks for one. */
export function linkTarget(item: RowMenuAction): { target?: "_blank"; rel?: "noopener" } {
	return item.newTab ? { target: "_blank", rel: "noopener" } : {};
}
