import { readAnswer } from "../i18n/error-text.js";
import { kitText } from "../i18n/kit-text.svelte.js";

/** The rule of `server/handle`'s `Clean`, for the browser: capitals pass, because the server lower-cases them. */
export const HANDLE_MAX = 39;
export const HANDLE_PATTERN = "[A-Za-z0-9]+(-[A-Za-z0-9]+)*";

function day(value: unknown): string {
	const date = typeof value === "string" ? new Date(value) : new Date(NaN);
	if (Number.isNaN(date.getTime())) return "";
	const lang = typeof document === "undefined" ? "" : document.documentElement.lang;
	return new Intl.DateTimeFormat(lang || undefined, { dateStyle: "medium" }).format(date);
}

/**
 * The sentence for a refusal of `server/handle` or `server/org`, in the current language: an API
 * answer, or an error that carries its fields. The one place for these texts. `rename_too_soon`
 * names the day when the answer has it as `rename_after` (RFC 3339).
 */
export function orgErrorText(error: unknown): string {
	const { code, values } = readAnswer(error);
	switch (code) {
		case "invalid_input":
			return kitText("org_name_rule", { max: HANDLE_MAX });
		case "name_unavailable":
			return kitText("org_error_taken");
		case "name_verified":
			return kitText("org_error_verified");
		case "name_not_proved":
			return kitText("org_error_not_proved");
		case "name_not_own":
			return kitText("org_error_not_own");
		case "name_not_taken":
			return kitText("org_error_not_taken");
		case "takeover_pending":
			return kitText("org_error_takeover_pending");
		case "takeover_not_due":
			return kitText("org_error_takeover_not_due");
		case "name_on_github":
			return kitText("org_error_github");
		case "unavailable":
			return kitText("org_error_unchecked");
		case "rename_too_soon": {
			const date = day(values.rename_after);
			return date ? kitText("org_error_soon_date", { date }) : kitText("org_error_soon");
		}
		case "rate_limited":
			return kitText("org_error_limited");
		case "org_limit":
			return kitText("org_error_limit");
		case "last_owner":
			return kitText("org_error_last_owner");
		case "personal_org":
			return kitText("org_error_personal");
		case "not_personal_org":
			return kitText("org_error_not_account");
		case "forbidden":
			return kitText("org_error_forbidden");
		case "project_same_org":
			return kitText("move_error_same");
		case "project_changed":
			return kitText("move_error_changed");
		case "project_move_blocked":
			return kitText("move_error_blocked");
		default:
			return kitText("error_general");
	}
}
