/** What `currentAction` reads of one AI SDK UI message part; other fields are ignored. */
export type ActionPart = { type: string; state?: string; text?: string; input?: unknown };

const ENDED = new Set(["output-available", "output-error", "output-denied"]);

/**
 * What the agent is doing now, from the parts of the reply that is still streaming (the AI SDK UI
 * message `server/uistream` feeds): the newest tool call that has not ended. Between two calls it
 * stays on the last one, so the line does not flicker, until the answer's text starts after it.
 *
 * `label` gives a tool's words; `undefined`, for a tool the product has no words for or when there
 * is nothing to report, leaves the line on its `idle` text.
 */
export function currentAction(
	parts: readonly ActionPart[],
	label: (tool: string, input: unknown) => string | undefined
): string | undefined {
	let last: ActionPart | undefined;
	let running: ActionPart | undefined;
	let answering = false;
	for (const part of parts) {
		if (part.type.startsWith("tool-")) {
			last = part;
			if (!ENDED.has(part.state ?? "")) running = part;
			answering = false;
		} else if (part.type === "text" && part.text?.trim()) {
			answering = true;
		}
	}
	const part = running ?? (answering ? undefined : last);
	return part && label(part.type.slice("tool-".length), part.input);
}
