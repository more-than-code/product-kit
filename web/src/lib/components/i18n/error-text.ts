import type { MessageValues } from "./messages.js";

export type ApiAnswer = {
	/** The refusal's code, `snake_case`. */
	code?: string;
	/** What the code alone does not say, for one that covers many refusals (`bad_request`). */
	reason?: string;
	/** The server's own sentence, in English. */
	message?: string;
	/** The answer's named fields, for the sentence's `{name}`s. */
	values: MessageValues;
};

const text = (value: unknown): string | undefined => (typeof value === "string" && value.trim() !== "" ? value : undefined);

function fields(value: unknown): Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value) ? (value as Record<string, unknown>) : {};
}

/**
 * Reads a refusal: the kit's answer (`{"error": "<code>", ...}`, docs/api-answers.md), Deploybot's
 * envelope (`{code, msg, payload}`), or an `Error` that carries either's fields. An error with no
 * code (a failed fetch) has no message for a person, so its own is left out.
 */
export function readAnswer(error: unknown): ApiAnswer {
	const answer = fields(error);
	const payload = fields(answer.payload);
	const code = text(answer.error) ?? text(answer.code);
	const values: Record<string, string | number> = {};
	for (const [name, value] of [...Object.entries(answer), ...Object.entries(payload)]) {
		if (typeof value === "string" || typeof value === "number") values[name] = value;
	}
	return {
		code,
		reason: text(answer.reason) ?? text(payload.reason),
		message: code || !(error instanceof Error) ? (text(answer.msg) ?? text(answer.message)) : undefined,
		values,
	};
}
