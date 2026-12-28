import { orgErrorText } from "../handle-field/index.js";
import { readAnswer } from "../i18n/error-text.js";
import { kitText } from "../i18n/kit-text.svelte.js";

/**
 * The sentence for a refusal of `server/project`, in the current language: an API answer, or an error
 * that carries its fields. The refusals of `server/org` that a project can meet are here too.
 */
export function projectErrorText(error: unknown): string {
	switch (readAnswer(error).code) {
		case "not_found":
			return kitText("project_error_gone");
		case "forbidden":
			return kitText("project_error_forbidden");
		case "not_project_member":
			return kitText("project_error_not_member");
		case "not_in_org":
			return kitText("project_error_not_in_org");
		case "already_project_member":
			return kitText("project_error_already");
		case "invite_invalid":
			return kitText("project_error_invite");
		case "personal_org":
			return kitText("project_error_account");
		case "rate_limited":
			return kitText("project_error_limited");
		case "invalid_input":
			return kitText("project_error_input");
		default:
			return orgErrorText(error);
	}
}
