/** A moment: a `Date`, milliseconds, or an ISO string. `YYYY-MM-DD` is that calendar day in every time zone. */
export type DateInput = Date | string | number | null | undefined;

export type Formats = {
	/** "22 Dec 2026"; `options` replace the default style, `timeZone` alone keeps it. */
	formatDate(value: DateInput, options?: Intl.DateTimeFormatOptions): string;
	/** "2:05 pm", or as `options` say. */
	formatTime(value: DateInput, options?: Intl.DateTimeFormatOptions): string;
	formatNumber(value: number | null | undefined, options?: Intl.NumberFormatOptions): string;
	/** "12.4 MB". Counts in 1024s; `base: 1000` counts in thousands, as disks do. */
	formatBytes(bytes: number | null | undefined, options?: { base?: 1000 | 1024 }): string;
	/** "2 days ago", "in 3 hours", "now". Pass a ticking `now` (milliseconds) to keep it current. */
	relativeTime(value: DateInput, now?: number): string;
};

const DAY = /^\d{4}-\d{2}-\d{2}$/;
/** Options that say how to read the clock, not which parts to show. */
const SETTINGS = new Set(["timeZone", "hour12", "hourCycle", "calendar", "numberingSystem", "localeMatcher", "formatMatcher"]);
const BYTE_UNITS = ["byte", "kilobyte", "megabyte", "gigabyte", "terabyte", "petabyte"];
const SECOND = 1000;
const RELATIVE: [Intl.RelativeTimeFormatUnit, number][] = [
	["year", 365 * 86_400 * SECOND],
	["month", 30 * 86_400 * SECOND],
	["week", 7 * 86_400 * SECOND],
	["day", 86_400 * SECOND],
	["hour", 3600 * SECOND],
	["minute", 60 * SECOND],
];

function toDate(value: DateInput): Date | null {
	if (value === null || value === undefined || value === "") return null;
	const date = new Date(value);
	return Number.isNaN(date.getTime()) ? null : date;
}

// A formatter is slow to make and a table needs one per cell, so each is made once.
const made = new Map<string, unknown>();

function once<T>(kind: string, tag: string, options: object, make: () => T): T {
	const key = `${kind} ${tag} ${JSON.stringify(options)}`;
	if (!made.has(key)) made.set(key, make());
	return made.get(key) as T;
}

/**
 * Dates, numbers, sizes and "2 days ago" in the language `tag` returns, over the browser's `Intl`.
 * A value that is missing or can't be read gives "", so the product picks its own word for that.
 */
export function createFormats(tag: () => string): Formats {
	function dateTime(value: DateInput, options: Intl.DateTimeFormatOptions, style: Intl.DateTimeFormatOptions): string {
		const date = toDate(value);
		if (!date) return "";
		const all = { ...(Object.keys(options).every((name) => SETTINGS.has(name)) ? style : {}), ...options };
		if (typeof value === "string" && DAY.test(value)) all.timeZone = "UTC";
		return once("date", tag(), all, () => new Intl.DateTimeFormat(tag(), all)).format(date);
	}

	function formatNumber(value: number | null | undefined, options: Intl.NumberFormatOptions = {}): string {
		if (value === null || value === undefined || !Number.isFinite(value)) return "";
		return once("number", tag(), options, () => new Intl.NumberFormat(tag(), options)).format(value);
	}

	return {
		formatDate: (value, options = {}) => dateTime(value, options, { dateStyle: "medium" }),
		formatTime: (value, options = {}) => dateTime(value, options, { hour: "numeric", minute: "2-digit" }),
		formatNumber,
		formatBytes(bytes, { base = 1024 } = {}) {
			if (bytes === null || bytes === undefined || !Number.isFinite(bytes) || bytes < 0) return "";
			const digits = (amount: number) => (amount < 100 ? 1 : 0);
			let amount = bytes;
			let unit = 0;
			// Rounded first, so a size just under the next unit is "1 MB", not "1,024 kB".
			while (Number(amount.toFixed(digits(amount))) >= base && unit < BYTE_UNITS.length - 1) {
				amount /= base;
				unit += 1;
			}
			// Intl's short form of a byte is the whole word ("512 byte").
			if (unit === 0) return `${formatNumber(amount, { maximumFractionDigits: 0 })} B`;
			return formatNumber(amount, { style: "unit", unit: BYTE_UNITS[unit], unitDisplay: "short", maximumFractionDigits: digits(amount) });
		},
		relativeTime(value, now = Date.now()) {
			const date = toDate(value);
			if (!date) return "";
			const away = date.getTime() - now;
			const [unit, size] = RELATIVE.find(([, ms]) => Math.abs(away) >= ms) ?? (["second", Infinity] as const);
			const options = { numeric: "auto" } as const;
			// Under a minute is "now". `|| 0` turns -0, which reads "0 seconds ago", into 0.
			return once("relative", tag(), options, () => new Intl.RelativeTimeFormat(tag(), options)).format(Math.round(away / size) || 0, unit);
		},
	};
}
