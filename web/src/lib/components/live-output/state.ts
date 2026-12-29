import type { OutputReader, OutputState, OutputStep } from "./output-reader.svelte.js";

export const STATE_TEXT = {
	running: "output_state_running",
	done: "output_state_done",
	failed: "output_state_failed",
	stopped: "output_state_stopped",
	unknown: "output_state_unknown",
} as const satisfies Record<OutputState, string>;

/** A step's state as it may be shown: a command that can't be running any more, or a word the kit does not know, is "unknown". */
export function stateOf(step: OutputStep, reader: OutputReader): OutputState {
	if (!Object.hasOwn(STATE_TEXT, step.state)) return "unknown";
	return step.state === "running" && (reader.ended || reader.gone) ? "unknown" : step.state;
}
