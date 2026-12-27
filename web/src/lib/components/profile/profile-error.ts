import { kitText } from "../i18n/kit-text.svelte.js";

/** `server/profile`'s limit, counted as `String.length` counts. */
export const NAME_MAX = 100;

/** The sentence for a refusal, from a form's `createAttempt`: `server/profile`'s codes here, the rest are the sign-in pages' own. */
export function profileErrorText({ code, error }: { code: string | undefined; error: string }): string {
	switch (code) {
		case "invalid_name":
			return kitText("profile_error_name", { max: NAME_MAX });
		case "invalid_picture":
		case "picture_too_large":
			return kitText("profile_error_picture");
		default:
			return error;
	}
}
