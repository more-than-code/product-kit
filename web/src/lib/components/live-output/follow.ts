import { getContext, setContext } from "svelte";

/** What the frame tells its body: whether the reader is at the newest output. */
export type Follow = {
	readonly following: boolean;
	/** Called when the person opened something: they read that now, unless the end is still in view. */
	opened(): void;
};

const KEY = Symbol("kit-live-output");

export const setFollow = (follow: Follow) => setContext(KEY, follow);
/** `undefined` outside a `LiveOutput`. */
export const getFollow = () => getContext<Follow | undefined>(KEY);
