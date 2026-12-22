import { getContext, setContext } from "svelte";

/** Set by `AppShell` for what it holds: the space around a page is already there. */
const FRAME = Symbol.for("kit-app-shell-frame");

export const setInFrame = () => setContext(FRAME, true);
export const isInFrame = () => getContext<true | undefined>(FRAME) === true;
