import { readAnswer } from "../i18n/error-text.js";
import { kitText } from "../i18n/kit-text.svelte.js";

/** The bounds of a new password, `server/password`'s `MinLength` and `MaxLength`, counted as `String.length` counts. */
export const PASSWORD_MIN = 10;
export const PASSWORD_MAX = 1024;

/** How long `postAccount` waits for an answer. */
const TIMEOUT = 30_000;

/** A refused or failed account call: what `postAccount` rejects with. */
export class AccountRefusal extends Error {
	constructor(
		/** The refusal's code (`invalid_credentials`), "network" when no answer came, "" for an answer with none. */
		readonly code: string,
		/** The HTTP status, 0 when no answer came. */
		readonly status: number,
		/** Seconds to wait, from `Retry-After` or the answer. */
		readonly retryAfter?: number
	) {
		super(`account call refused: ${code || status}`);
		this.name = "AccountRefusal";
	}
}

/**
 * Posts JSON to one of the product's account routes and returns the answer (the `payload` of a
 * `{ code, msg, payload }` envelope). It rejects with an `AccountRefusal`, also on a 401, and never
 * sends the person to the sign-in page: on these routes a 401 is a wrong password or a used link, not
 * an ended session. So call it instead of the product's own API client. `fetchFn` is `csrfFetch(…)`
 * where the API wants the header on writes.
 */
export async function postAccount<T = unknown>(url: string, body: object, fetchFn: typeof fetch = fetch): Promise<T> {
	let response: Response;
	let answer: unknown;
	try {
		response = await fetchFn(url, {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			credentials: "same-origin",
			body: JSON.stringify(body),
			signal: AbortSignal.timeout(TIMEOUT),
		});
		const text = await response.text();
		try {
			answer = JSON.parse(text);
		} catch {
			answer = undefined; // A proxy's HTML page, or an empty answer.
		}
	} catch {
		throw new AccountRefusal("network", 0);
	}
	if (response.ok) {
		const envelope = answer as { code?: unknown; payload?: T } | undefined;
		return envelope?.code !== undefined && envelope.payload !== undefined ? envelope.payload : (answer as T);
	}
	const { code, values } = readAnswer(answer);
	const header = response.headers.get("Retry-After") ?? "";
	const wait = Number(/^\d+$/.test(header) ? header : (values.retryAfter ?? values.retry_after));
	throw new AccountRefusal(code ?? "", response.status, Number.isFinite(wait) ? wait : undefined);
}

/** The code of a refusal: an `AccountRefusal`'s, an API answer's or an error's that carries one. */
export function refusalCode(error: unknown): string | undefined {
	return readAnswer(error).code;
}

/** The sentence for a refusal of `server/account`, `server/signup` or `server/standing`, in the current language. The one place for these texts. */
export function accountErrorText(error: unknown): string {
	const { code, values } = readAnswer(error);
	switch (code) {
		case "invalid_credentials":
			return kitText("signin_error_credentials");
		case "email_unverified":
			return kitText("signin_unverified_title");
		case "email_taken":
			return kitText("signin_error_taken");
		case "weak_password":
			return kitText("signin_error_weak", { min: PASSWORD_MIN, max: PASSWORD_MAX });
		case "invalid_token":
			return kitText("signin_link_dead_title");
		case "invalid":
		case "bad_request":
		case "invalid_input":
			return kitText("signin_error_invalid");
		case "rate_limited": {
			const seconds = Number(values.retryAfter ?? values.retry_after);
			if (!(seconds > 0)) return kitText("signin_error_limited");
			// A daily limit can have most of a day left. From 90 minutes up, so never "1 hours".
			return seconds > 90 * 60
				? kitText("signin_error_limited_hours", { hours: Math.ceil(seconds / 3600) })
				: kitText("signin_error_limited_minutes", { minutes: Math.ceil(seconds / 60) });
		}
		case "sign_ups_full":
			return kitText("signin_error_sign_ups_full");
		case "wrong_password":
			return kitText("signin_error_wrong_password");
		case "sign_in_first":
			return kitText("signin_error_first");
		case "identity_unverified":
			return kitText("signin_error_identity_unverified");
		case "identity_conflict":
			return kitText("signin_error_identity_conflict");
		case "identity_taken":
			return kitText("signin_error_identity_taken");
		case "wrong_account":
			return kitText("signin_error_wrong_account");
		case "proof_needed":
			return kitText("signin_error_proof_needed");
		case "has_password":
			return kitText("signin_error_has_password");
		case "last_method":
			return kitText("signin_error_last_method");
		case "human_check_needed":
			return kitText("human_check_error_needed");
		case "human_check_failed":
			return kitText("human_check_error_failed");
		case "human_check_unavailable":
			return kitText("human_check_error_unavailable");
		case "signup_invite_only":
			return kitText("signin_error_invite_only");
		case "signup_closed":
			return kitText("signin_error_closed");
		case "signup_full":
			return kitText("signin_error_full");
		case "account_blocked":
			return kitText("signin_error_blocked");
		case "account_leaving":
			return kitText("deletion_leaving");
		case "deletion_started":
			return kitText("deletion_started");
		case "network":
			return kitText("signin_error_network");
		default:
			return kitText("error_general");
	}
}
