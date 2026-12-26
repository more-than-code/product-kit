// Long texts on an approval page (Product Kit 7mmb): closed above the buttons, open under them.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { textChange } from "../lib/components/approval/texts.js";
import ApprovalFixture from "./ApprovalFixture.svelte";

let app: Record<string, unknown> | undefined;
const scrolled = vi.fn();
beforeAll(() => {
	vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
	Element.prototype.scrollIntoView = scrolled;
});
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	scrolled.mockClear();
	vi.restoreAllMocks();
});

const q = (s: string) => document.querySelector<HTMLElement>(s);
const all = (s: string) => [...document.querySelectorAll<HTMLElement>(s)];
const rows = () => all("[data-slot=approval-text-row]");
const decision = () => q("[data-decision]")!;
const press = async (el: HTMLElement) => {
	el.click();
	flushSync();
	await tick();
};
/** Whether `a` comes before `b` on the page. */
const before = (a: Element, b: Element) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

function show(initial: Record<string, unknown>) {
	const props = $state(initial);
	app = mount(ApprovalFixture, { target: document.body, props: props as never });
	flushSync();
	return props;
}

const numbered = (n: number, word = "line") => Array.from({ length: n }, (_, i) => `${word} ${i + 1}`).join("\n");
const long = { key: "content", label: "Text of the note", before: numbered(20), after: numbered(20, "new") };
const short = { key: "tags", label: "Tags", before: "a\nb", after: "a\nc" };

describe("textChange", () => {
	it("counts the changed lines", () => {
		expect(textChange({ before: "a\nb\nc", after: "a\nx\ny\nc" })).toEqual({ long: false, added: 2, removed: 1 });
		expect(textChange({ after: "a\nb" })).toEqual({ long: false, added: 2, removed: 0 });
	});

	it("is long past 12 lines on the page, and counts a long paragraph as the lines it takes", () => {
		expect(textChange({ after: numbered(12) }).long).toBe(false);
		expect(textChange({ after: numbered(13) }).long).toBe(true);
		expect(textChange({ after: "x".repeat(80 * 12) }).long).toBe(false);
		expect(textChange({ after: "x".repeat(80 * 12 + 1) }).long).toBe(true);
	});

	it("stays short for one changed line in a long text, and for line endings alone", () => {
		expect(textChange({ before: numbered(500), after: `${numbered(500)} more` }).long).toBe(false);
		expect(textChange({ before: numbered(500), after: numbered(500).replaceAll("\n", "\r\n") })).toEqual({ long: false, added: 0, removed: 0 });
	});
});

describe("ApprovalCard texts", () => {
	it("starts with a long text closed, says how much changed and that it is unread, above the buttons", () => {
		show({ texts: [long] });
		const [row] = rows();
		expect(row.getAttribute("aria-expanded")).toBe("false");
		expect(row.textContent).toContain("Text of the note");
		expect(row.textContent).toContain("Lines added: 20");
		expect(row.textContent).toContain("Lines removed: 20");
		expect(row.textContent).toContain("You have not opened it yet.");
		expect(row.textContent).toContain("Show changes");
		expect(q("[data-slot=text-diff]")).toBeNull();
		expect(before(row, decision())).toBe(true);
		expect(decision().className).not.toContain("sticky");
	});

	it("opens it under the buttons, which stay at the top, and closes it again as read", async () => {
		show({ texts: [long] });
		await press(rows()[0]);
		const text = document.getElementById(rows()[0].getAttribute("aria-controls")!)!;
		expect(text.querySelector("[data-slot=text-diff]")).not.toBeNull();
		expect(before(decision(), text)).toBe(true);
		expect(decision().className).toContain("sticky");
		expect(q("[data-slot=approval-card]")!.className).not.toContain("overflow-hidden");
		expect(q("[data-slot=approval-text-unread]")).toBeNull();
		expect(rows()[0].textContent).toContain("Hide changes");
		await press(rows()[0]);
		expect(q("[data-slot=text-diff]")).toBeNull();
		expect(decision().className).not.toContain("sticky");
		expect(q("[data-slot=approval-text-unread]")).toBeNull();
	});

	it("shows a short text open above the buttons, with no row", () => {
		show({ texts: [short] });
		expect(rows()).toHaveLength(0);
		expect(before(q("[data-slot=text-diff]")!, decision())).toBe(true);
		expect(q("[data-slot=approval-card]")!.className).toContain("overflow-hidden");
	});

	it("opens each long text by itself", async () => {
		show({ texts: [long, short, { ...long, key: "summary", label: "Summary" }] });
		expect(rows()).toHaveLength(2);
		await press(rows()[1]);
		expect(rows().map((row) => row.getAttribute("aria-expanded"))).toEqual(["false", "true"]);
		expect(all("[data-slot=approval-text-unread]")).toHaveLength(1);
	});

	it("scrolls to a text that opened out of sight, and only then", async () => {
		const top = vi.spyOn(Element.prototype, "getBoundingClientRect").mockReturnValue({ top: 100 } as DOMRect);
		show({ texts: [long, { ...long, key: "summary" }] });
		await press(rows()[0]);
		expect(scrolled).not.toHaveBeenCalled();
		top.mockReturnValue({ top: window.innerHeight } as DOMRect);
		await press(rows()[1]);
		expect(scrolled).toHaveBeenCalledTimes(1);
	});

	it("keeps an open text open when the same change is read again, and closes one that changed", async () => {
		const props = show({ texts: [long] });
		await press(rows()[0]);
		props.texts = [{ ...long }];
		flushSync();
		expect(rows()[0].getAttribute("aria-expanded")).toBe("true");
		props.texts = [{ ...long, after: numbered(30, "other") }];
		flushSync();
		expect(rows()[0].getAttribute("aria-expanded")).toBe("false");
		expect(q("[data-slot=approval-text-unread]")).not.toBeNull();
		await press(rows()[0]);
		props.texts = [{ ...long, before: numbered(30, "older"), after: numbered(30, "other") }]; // only what is there now moved on
		flushSync();
		expect(rows()[0].getAttribute("aria-expanded")).toBe("false");
	});

	it("shows a failed decision beside the buttons while a text is open", async () => {
		show({ texts: [long], error: "Couldn't send it." });
		expect(decision().textContent).not.toContain("Couldn't send it.");
		await press(rows()[0]);
		expect(decision().textContent).toContain("Couldn't send it.");
		expect(document.body.textContent!.split("Couldn't send it.")).toHaveLength(2);
	});

	it("has no texts once it is decided", async () => {
		const props = show({ texts: [long, short] });
		await press(rows()[0]);
		props.status = "approved";
		flushSync();
		expect(rows()).toHaveLength(0);
		expect(q("[data-slot=text-diff]")).toBeNull();
	});
});
