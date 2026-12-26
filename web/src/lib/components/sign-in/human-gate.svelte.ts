import { AccountRefusal, refusalCode } from "./answer.js";

/** What a card needs to ask for a person (`humanCheck={{ siteKey }}`). */
export type HumanCheckOptions = {
	/** The site key of the product's Turnstile widget. Its secret key stays on the server (`account.Config.HumanCheck`). */
	siteKey: string;
};

export type HumanGate = ReturnType<typeof createHumanGate>;

/**
 * One card's check that a person is there. The server asks for it only on a busy day, so nothing shows
 * before a call was refused with `human_check_needed`. Then the box shows, and the call goes again by
 * itself once it passed. From then on every call of the card brings a token of its own.
 */
export function createHumanGate(options: () => HumanCheckOptions | undefined, action: "sign-up" | "reset") {
	let needed = false;
	let shown = $state(false);
	/** Another number is a new box, since a token works once. */
	let round = $state(0);
	let ready: string | null = null;
	let waiting = $state.raw<{ resolve: (token: string) => void; reject: (error: unknown) => void } | undefined>();

	function pass(): Promise<string> {
		if (ready) {
			const token = ready;
			ready = null;
			return Promise.resolve(token);
		}
		shown = true;
		return new Promise((resolve, reject) => (waiting = { resolve, reject }));
	}

	function hide(): void {
		shown = false;
		ready = null;
		waiting = undefined;
	}

	async function sendWithToken<T>(call: (token: string) => Promise<T>, still: () => boolean): Promise<T> {
		try {
			const token = await pass();
			if (!still()) {
				ready = token;
				return new Promise(() => {});
			}
			const value = await call(token);
			hide();
			return value;
		} catch (error) {
			hide();
			if (refusalCode(error) === "human_check_failed") {
				round++;
				shown = true;
			}
			throw error;
		}
	}

	return {
		action,
		get siteKey(): string {
			return options()?.siteKey ?? "";
		},
		get shown(): boolean {
			return shown;
		},
		/** The call waits for the person, so another way in is open to them. */
		get asking(): boolean {
			return !!waiting;
		},
		get round(): number {
			return round;
		},
		/** The box's answer. */
		onpass(token: string | null): void {
			if (token && waiting) {
				waiting.resolve(token);
				waiting = undefined;
			} else ready = token;
		},
		/** The box cannot load: the call is refused as when the server could not ask. */
		onfail(): void {
			waiting?.reject(new AccountRefusal("human_check_unavailable", 0));
			hide();
		},
		/** The form went away, or the person took another way in, and its call with it. */
		leave: hide,
		/**
		 * Makes the product's call, with a token when the server wants one. After the wait for the person
		 * `still` says whether the call may go. If not it is dropped, and its token waits for the next one.
		 */
		async send<T>(call: (token?: string) => Promise<T>, still: () => boolean = () => true): Promise<T> {
			if (!options()?.siteKey) return call();
			if (!needed) {
				try {
					return await call();
				} catch (error) {
					if (refusalCode(error) !== "human_check_needed") throw error;
					needed = true;
				}
			}
			return sendWithToken(call, still);
		},
	};
}
