import { MediaQuery } from "svelte/reactivity";

/**
 * The one boundary between the phone layout and the wide one: the screen's width, below Tailwind's
 * `sm` (640 px). Components that swap an element for another read `phone.current`; sizes use
 * `max-sm:` classes. Lifted from Deploybot's console (`console/src/lib/phone.ts`).
 */
let forced: boolean | null = null;

/**
 * Made on first read, not when the package is imported, so importing the root entry (`cn`) never
 * touches `matchMedia`. Where there is none (a test DOM), the query reads false.
 */
function lazyQuery(text: string): { readonly current: boolean } {
	let query: MediaQuery | undefined;
	return {
		get current() {
			if (typeof window !== "undefined" && typeof window.matchMedia !== "function") return false;
			query ??= new MediaQuery(text, false);
			return query.current;
		},
	};
}

const narrow = lazyQuery("(max-width: 639.98px)");
const roomy = lazyQuery("(min-width: 1024px)");
const hoverless = lazyQuery("(hover: none)");

export const phone = {
	get current(): boolean {
		return forced ?? narrow.current;
	},
};

/** Room for a panel beside the page instead of over it (`ChatPanel`). */
export const besidePage = {
	get current(): boolean {
		return !forced && roomy.current;
	},
};

/** Where no tooltip can show: the phone layout, or a screen of any width that cannot hover. */
export const tapToOpen = {
	get current(): boolean {
		return forced ?? (narrow.current || hoverless.current);
	},
};

/** Tests render where no media query matches: `true` renders the phone layout, `null` undoes it. */
export function forcePhone(value: boolean | null): void {
	forced = value;
}

/**
 * A row of a bottom sheet: a link or a button, at least 48 px high, whose text wraps. `!` keeps the 48 px
 * over a product's phone rule that gives every button 44 px (Deploybot's `app.css`).
 */
export const SHEET_ROW =
	"hover:bg-muted focus-visible:outline-ring flex min-h-12! w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-base focus-visible:outline-2";
/** A group heading inside a bottom sheet. */
export const SHEET_HEADING = "text-muted-foreground px-3 pt-1 pb-1 text-xs font-medium";
/** A rule between the groups of a bottom sheet. */
export const SHEET_RULE = "bg-border my-2 h-px shrink-0";

/**
 * Keeps `--keyboard-inset` on the root element equal to the height the on-screen keyboard covers,
 * so a dialog anchored to the bottom (the kit's Confirm on a phone) sits above it. Returns the
 * cleanup. Optional: without it the inset is 0.
 */
export function watchKeyboard(win: Window = window): () => void {
	const view = win.visualViewport;
	if (!view) return () => {};
	const set = () => {
		const inset = Math.max(0, Math.round(win.innerHeight - view.height - view.offsetTop));
		win.document.documentElement.style.setProperty("--keyboard-inset", `${inset}px`);
	};
	set();
	view.addEventListener("resize", set);
	view.addEventListener("scroll", set);
	return () => {
		view.removeEventListener("resize", set);
		view.removeEventListener("scroll", set);
	};
}
