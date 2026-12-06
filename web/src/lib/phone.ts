import { MediaQuery } from "svelte/reactivity";

/**
 * The one boundary between the phone layout and the wide one: the screen's width, below Tailwind's
 * `sm` (640 px). Components that swap an element (a dialog for a bottom sheet) read `phone.current`;
 * sizes use `max-sm:` classes. Lifted from Deploybot's console (`$lib/phone`).
 */
const query = new MediaQuery("(max-width: 639.98px)", false);
let forced: boolean | null = null;

export const phone = {
	get current(): boolean {
		return forced ?? query.current;
	},
};

/** For tests, where no media query matches: `true` renders the phone layout, `null` undoes it. */
export function forcePhone(value: boolean | null): void {
	forced = value;
}
