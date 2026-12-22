import type { BadgeTone } from "../badge/index.js";

/** `ended`: the other service no longer takes the stored token; connecting again repairs it. */
export type ConnectionStatus = "disconnected" | "connected" | "ended";

/** The status badge's tone, the same on the panel and the row. */
export const STATUS_TONES: Record<ConnectionStatus, BadgeTone> = { disconnected: "neutral", connected: "success", ended: "warning" };
