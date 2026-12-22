// The report card of the shared feedback channel (Product Kit 9wg9).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanReport, REPORT_DETAILS_MAX, REPORT_TITLE_MAX, ReportCard, type ReportDraft } from "../lib/components/report-card/index.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const send = () => q<HTMLButtonElement>("[data-report=send]");
const cancel = () => q<HTMLButtonElement>("[data-report=cancel]");
const title = () => q<HTMLInputElement>("[name=report-title]")!;
const details = () => q<HTMLTextAreaElement>("[name=report-details]")!;
const statusLine = () => q("[data-slot=report-status]")!;

const words = {
	title: "Report to the team",
	kindLabel: "Kind",
	defectLabel: "Problem",
	requirementLabel: "Idea",
	titleLabel: "Title",
	detailsLabel: "Details",
	hint: "Nothing is sent before you press Send.",
	sendLabel: "Send",
	sendingLabel: "Sending…",
	cancelLabel: "Cancel",
	sentText: "Sent. Thank you!",
	failedText: "Couldn't send it.",
	limitedText: "You've sent 10 reports today.",
};
const draft: ReportDraft = { kind: "defect", title: "The microphone stops", details: "It stops after one word." };

function show(more: Record<string, unknown> = {}) {
	const props = $state({ ...words, report: draft, status: "draft", onsend: vi.fn(), oncancel: vi.fn(), ...more });
	app = mount(ReportCard as never, { target: document.body, props } as never);
	flushSync();
	return props;
}
function type(field: HTMLInputElement | HTMLTextAreaElement, value: string) {
	field.value = value;
	field.dispatchEvent(new Event("input", { bubbles: true }));
	flushSync();
}

describe("cleanReport", () => {
	it("puts the title on one line, trims both texts and cuts them to the limits", () => {
		const out = cleanReport({ kind: "requirement", title: "  a \r\n b\n", details: `  ${"x".repeat(5000)}` });
		expect(out.title).toBe("a b");
		expect(out.details).toHaveLength(REPORT_DETAILS_MAX);
		expect(out.kind).toBe("requirement");
	});
	it("leaves no half emoji at the cut, and reads an unknown kind as a problem", () => {
		const out = cleanReport({ kind: "other" as never, title: `${"x".repeat(REPORT_TITLE_MAX - 1)}😀`, details: "d" });
		expect(out.title).toBe("x".repeat(REPORT_TITLE_MAX - 1));
		expect(out.kind).toBe("defect");
	});
});

describe("ReportCard", () => {
	it("shows the draft in named fields, and takes no focus on load", () => {
		show();
		const card = q("[data-slot=report-card]")!;
		expect(card.getAttribute("role")).toBe("group");
		expect(document.getElementById(card.getAttribute("aria-labelledby")!)!.textContent).toBe(words.title);
		expect(q("h3")!.textContent).toBe(words.title);
		expect(q("[role=radiogroup]")!.getAttribute("aria-label")).toBe("Kind");
		expect(q("[data-report-kind=defect]")!.getAttribute("aria-checked")).toBe("true");
		expect(q(`label[for="${title().id}"]`)!.textContent).toBe("Title");
		expect(q(`label[for="${details().id}"]`)!.textContent).toBe("Details");
		expect([title().value, details().value]).toEqual([draft.title, draft.details]);
		expect([title().maxLength, details().maxLength]).toEqual([120, 4000]);
		expect(document.getElementById(send()!.getAttribute("aria-describedby")!)!.textContent).toBe(words.hint);
		expect(statusLine().textContent).toBe("");
		expect(document.activeElement).toBe(document.body);
	});

	it("sends what the person edited, cleaned", () => {
		const props = show();
		q("[data-report-kind=requirement]")!.click();
		flushSync();
		type(title(), "  Dark mode ");
		type(details(), "For the evening\n\nplease ");
		send()!.click();
		expect(props.onsend).toHaveBeenCalledExactlyOnceWith({ kind: "requirement", title: "Dark mode", details: "For the evening\n\nplease" });
	});

	it("does not send with an empty title or details, nor on Enter in the title", () => {
		const props = show();
		title().dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
		expect(q("form")).toBeNull();
		type(title(), "   ");
		expect(send()!.disabled).toBe(true);
		type(title(), "x");
		type(details(), "\n");
		expect(send()!.disabled).toBe(true);
		send()!.click();
		expect(props.onsend).not.toHaveBeenCalled();
	});

	it("locks everything while sending", () => {
		const props = show({ status: "sending" });
		expect(send()!.textContent).toBe("Sending…");
		expect(send()!.getAttribute("aria-busy")).toBe("true");
		for (const el of [send()!, cancel()!, title(), details(), q<HTMLButtonElement>("[data-report-kind=defect]")!]) expect(el.disabled).toBe(true);
		send()!.click();
		cancel()!.click();
		expect(props.onsend).not.toHaveBeenCalled();
		expect(props.oncancel).not.toHaveBeenCalled();
	});

	it.each([
		["failed", "error", words.failedText],
		["limited", "warning", words.limitedText],
	])("%s keeps what was typed, says why and gives focus back to Send", (status, tone, text) => {
		const props = show();
		type(details(), "Edited");
		send()!.focus();
		send()!.click();
		props.status = "sending";
		flushSync();
		send()!.blur(); // a browser drops the focus of a disabled button; jsdom does not
		props.status = status;
		flushSync();
		const notice = q("[data-slot=notice]")!;
		expect(notice.dataset.tone).toBe(tone);
		expect(notice.textContent!.trim()).toBe(text);
		expect(send()!.getAttribute("aria-describedby")!.split(" ")[0]).toBe(notice.parentElement!.id);
		expect(details().value).toBe("Edited");
		expect(send()!.disabled).toBe(false);
		expect(document.activeElement).toBe(send());
	});

	it("once sent, shows the sent title and the thanks on the same status line, and focuses the heading", () => {
		const props = show();
		const line = statusLine();
		type(title(), "Mic stops");
		send()!.click();
		props.status = "sending";
		flushSync();
		props.status = "sent";
		flushSync();
		expect(statusLine()).toBe(line);
		expect(line.textContent).toBe(words.sentText);
		expect(q("[data-slot=report-sent-title]")!.textContent).toBe("Mic stops");
		expect(document.querySelectorAll("button, input, textarea")).toHaveLength(0);
		expect(document.activeElement).toBe(q("h3"));
	});

	it("leaves focus the person moved, and takes none when a sent card loads", () => {
		const other = document.createElement("input");
		document.body.append(other);
		const props = show();
		send()!.click();
		other.focus();
		props.status = "sent";
		flushSync();
		expect(document.activeElement).toBe(other);
		unmount(app!);
		other.remove();
		show({ status: "sent" });
		expect(document.activeElement).toBe(document.body);
		expect(q("[data-slot=report-sent-title]")!.textContent).toBe(draft.title);
	});

	it("cancels, and shows the reporter's role only when given", () => {
		const props = show({ reporter: "Sent as: learner" });
		expect(q("[data-slot=report-reporter]")!.textContent).toBe("Sent as: learner");
		cancel()!.click();
		expect(props.oncancel).toHaveBeenCalledTimes(1);
		unmount(app!);
		show();
		expect(q("[data-slot=report-reporter]")).toBeNull();
	});

	const three = [1, 2, 3].map((n) => ({ id: `p${n}`, src: `/media/${n}.png`, label: `Picture ${n}` }));
	const pictureWords = { picturesLabel: "Pictures", removePictureLabel: (p: { label: string }) => `Remove ${p.label}` };
	const removers = () => [...document.querySelectorAll<HTMLButtonElement>("[data-report=remove-picture]")];
	function showPictures(more: Record<string, unknown> = {}) {
		const props = show({
			pictures: three,
			...pictureWords,
			onremovepicture: vi.fn((id: string) => (props.pictures = (props.pictures as unknown as typeof three).filter((p) => p.id !== id) as never)),
			...more,
		}) as ReturnType<typeof show> & { pictures: unknown; onremovepicture: ReturnType<typeof vi.fn> };
		return props;
	}

	it("shows each picture with its own remove button, and none without pictures", () => {
		showPictures();
		expect(q("[data-slot=report-pictures]")!.getAttribute("aria-label")).toBe("Pictures");
		expect([...document.querySelectorAll("img")].map((i) => [i.getAttribute("src"), i.alt])).toEqual(three.map((p) => [p.src, p.label]));
		expect(removers().map((b) => b.getAttribute("aria-label"))).toEqual(["Remove Picture 1", "Remove Picture 2", "Remove Picture 3"]);
		unmount(app!);
		for (const pictures of [undefined, []]) {
			show({ pictures });
			expect(q("[data-slot=report-pictures]")).toBeNull();
			expect(document.querySelectorAll("img, button:not([role=radio])")).toHaveLength(2);
			unmount(app!);
		}
		app = undefined;
	});

	it("removes the picture asked for, keeps what was typed and moves focus on", () => {
		const props = showPictures();
		type(details(), "Edited");
		const remove = (index: number) => {
			removers()[index].focus();
			removers()[index].click();
			flushSync();
		};
		remove(1);
		expect(props.onremovepicture).toHaveBeenCalledExactlyOnceWith("p2");
		expect(document.activeElement!.getAttribute("aria-label")).toBe("Remove Picture 3");
		remove(1);
		expect(document.activeElement!.getAttribute("aria-label")).toBe("Remove Picture 1");
		remove(0);
		expect(document.activeElement).toBe(send());
		expect(q("[data-slot=report-pictures]")).toBeNull();
		expect(details().value).toBe("Edited");
		send()!.click();
		expect(props.onsend).toHaveBeenCalledExactlyOnceWith({ ...draft, details: "Edited" });
	});

	it("moves focus on when the product takes the picture out of the same list", () => {
		const pictures = $state([...three]);
		showPictures({ pictures, onremovepicture: (id: string) => pictures.splice(pictures.findIndex((p) => p.id === id), 1) });
		for (const next of ["Remove Picture 3", "Remove Picture 1", "Send"]) {
			const button = removers()[1] ?? removers()[0];
			button.focus();
			button.click();
			flushSync();
			expect(document.activeElement!.getAttribute("aria-label") ?? document.activeElement!.textContent!.trim()).toBe(next);
		}
	});

	it("gives focus to the heading when the last picture goes and Send is off", () => {
		showPictures({ pictures: three.slice(0, 1), report: { ...draft, details: "" } });
		removers()[0].focus();
		removers()[0].click();
		flushSync();
		expect(document.activeElement).toBe(q("h3"));
	});

	it("keeps the pictures while sending and after a failure, and shows none once sent", () => {
		const props = showPictures({ status: "sending" });
		expect(removers().every((b) => b.disabled)).toBe(true);
		props.status = "failed";
		flushSync();
		expect(removers().map((b) => b.disabled)).toEqual([false, false, false]);
		props.status = "sent";
		flushSync();
		expect(document.querySelectorAll("img, button")).toHaveLength(0);
	});

	it("shows every string as text", () => {
		const hostile = "<img src=x onerror=alert(1)> <script>alert(1)</script>";
		const all = Object.fromEntries(Object.keys(words).map((k) => [k, hostile]));
		for (const status of ["draft", "failed", "limited", "sent"]) {
			show({ ...all, reporter: hostile, status, report: { kind: "defect", title: hostile, details: hostile } });
			expect(document.querySelectorAll("img, script")).toHaveLength(0);
			expect(document.body.textContent).toContain(hostile);
			unmount(app!);
			app = undefined;
		}
	});
});
