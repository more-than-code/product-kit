import { HELP_TIP_CLOSED, helpTipNext, type HelpTipEvent } from "./help-tip.js";

/** Closes the tip that is open, so a page shows one at a time. */
let closeOpen: (() => void) | null = null;

/**
 * Opens and closes one tip by mouse, keyboard and touch, for `HelpTip` and `ClampText`. Make it
 * while a component is set up: it cleans up after itself when the component goes.
 */
export class TipControl {
	#tip = $state.raw(HELP_TIP_CLOSED);
	#timer: ReturnType<typeof setTimeout> | undefined;
	#hoverWait: number;

	/** `hoverWait`: how long (ms) the mouse rests on the trigger before the tip shows. */
	constructor(hoverWait = 0) {
		this.#hoverWait = hoverWait;
		$effect(() => () => {
			clearTimeout(this.#timer);
			if (closeOpen === this.dismiss) closeOpen = null;
		});
	}

	get open(): boolean {
		return this.#tip.open;
	}

	#send(event: HelpTipEvent) {
		clearTimeout(this.#timer);
		this.#tip = helpTipNext(this.#tip, event);
		if (this.open && closeOpen !== this.dismiss) {
			closeOpen?.();
			closeOpen = this.dismiss;
		} else if (!this.open && closeOpen === this.dismiss) closeOpen = null;
	}

	dismiss = () => this.#send("dismiss");
	blur = () => this.#send("blur");
	focus = (event: FocusEvent) => {
		if ((event.currentTarget as Element).matches(":focus-visible")) this.#send("focus");
	};
	press = (event: Event) => {
		event.preventDefault();
		event.stopPropagation();
		this.#send("press");
	};
	pressKey = (event: KeyboardEvent) => {
		if (event.key === "Enter" || event.key === " ") this.press(event);
	};
	enter = (event: PointerEvent) => {
		if (event.pointerType !== "mouse") return;
		clearTimeout(this.#timer);
		if (this.open || this.#hoverWait === 0) this.#send("hover");
		else this.#timer = setTimeout(() => this.#send("hover"), this.#hoverWait);
	};
	/** A short wait, so the mouse can move from the trigger onto the panel. */
	leave = (event: PointerEvent) => {
		if (event.pointerType !== "mouse") return;
		clearTimeout(this.#timer);
		this.#timer = setTimeout(() => this.#send("leave"), 150);
	};
}
