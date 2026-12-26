import { accountErrorText, refusalCode } from "./answer.js";

export type Outcome<T> = { ok: true; value: T } | { ok: false; code: string | undefined };

/** One form's call: `busy` while it runs, and the refusal's text, which follows the language. */
export function createAttempt() {
	let busy = $state(false);
	let tried = $state(false);
	let failure = $state.raw<{ error: unknown } | null>(null);
	/** Counts the calls: one that a later call overtook changes nothing. */
	let calls = 0;

	return {
		get busy(): boolean {
			return busy;
		},
		/** A call was made, so an error the page was opened with is old. */
		get tried(): boolean {
			return tried;
		},
		get error(): string {
			return failure ? accountErrorText(failure.error) : "";
		},
		/** The refusal's code; undefined with no refusal, and for an answer without one. */
		get code(): string | undefined {
			return failure ? refusalCode(failure.error) : undefined;
		},
		clear(): void {
			failure = null;
		},
		/** For a page the browser brings back from its cache after a sign-in left it busy, and a call that is dropped unsent. */
		release(): void {
			busy = false;
		},
		/** Runs `call`. With `hold` a success stays busy: the product is taking the person to the next page. */
		async run<T>(call: () => T | Promise<T>, hold = false): Promise<Outcome<T>> {
			const mine = ++calls;
			busy = true;
			tried = true;
			failure = null;
			try {
				const value = await call();
				if (!hold && mine === calls) busy = false;
				return { ok: true, value };
			} catch (error) {
				if (mine === calls) {
					busy = false;
					failure = { error };
				}
				return { ok: false, code: refusalCode(error) };
			}
		},
	};
}

/** Enough to catch a slip; the server decides (`account.NormalEmail`). */
export function looksLikeEmail(value: string): boolean {
	return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value.trim());
}
