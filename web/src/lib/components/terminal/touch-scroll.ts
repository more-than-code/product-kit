import type { Terminal } from "@xterm/xterm";

/** A finger that moves less is still a tap. */
const TAP_PX = 8;

/**
 * Scrolls the terminal with one finger, which xterm.js does not do itself: its kept lines, or, for a
 * full-screen program, what a mouse wheel does there. A tap stays a tap and opens the keyboard. Returns
 * the cleanup.
 */
export function scrollByTouch(term: Terminal, box: HTMLElement): () => void {
	let start: number | undefined;
	let last = 0;
	let moving = false;

	function scroll(lines: number, { clientX, clientY }: Touch) {
		const byProgram = term.modes.mouseTrackingMode !== "none" || term.buffer.active.type === "alternate";
		if (!byProgram) return term.scrollLines(lines);
		// xterm.js turns a wheel into arrow keys or into the report the program asked for: one for each event.
		for (let i = 0; i < Math.abs(lines); i++) {
			const wheel = { deltaY: Math.sign(lines), deltaMode: WheelEvent.DOM_DELTA_LINE, clientX, clientY, bubbles: true, cancelable: true };
			term.element?.dispatchEvent(new WheelEvent("wheel", wheel));
		}
	}

	const onStart = (event: TouchEvent) => {
		const touch = event.touches.length === 1 ? event.touches[0] : undefined;
		start = touch?.clientY;
		last = touch?.clientY ?? 0;
		moving = false;
	};
	const onMove = (event: TouchEvent) => {
		const touch = event.touches[0];
		if (start === undefined || event.touches.length !== 1 || !touch) return;
		moving ||= Math.abs(touch.clientY - start) > TAP_PX;
		if (!moving) return;
		if (event.cancelable) event.preventDefault();
		const line = box.clientHeight / term.rows;
		const lines = Math.trunc((last - touch.clientY) / line);
		if (!lines) return;
		last -= lines * line;
		scroll(lines, touch);
	};

	box.addEventListener("touchstart", onStart, { passive: true });
	box.addEventListener("touchmove", onMove, { passive: false });
	return () => {
		box.removeEventListener("touchstart", onStart);
		box.removeEventListener("touchmove", onMove);
	};
}
