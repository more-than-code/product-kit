// The report card of the shared feedback channel.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanReport, REPORT_DETAILS_MAX, REPORT_NOTE_MAX, REPORT_TITLE_MAX, ReportAdditionCard, ReportCard, type ReportDraft } from "../lib/components/report-card/index.js";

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
		const props = show({ reporter: "Sent as: member" });
		expect(q("[data-slot=report-reporter]")!.textContent).toBe("Sent as: member");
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

	const joinButton = () => q<HTMLButtonElement>("[data-report=join]");
	const matchWords = { text: "This may already be reported.", joinLabel: "Me too", sendLabel: "Send mine anyway" };

	it("offers to join an earlier report, and still sends a new one", () => {
		const onjoin = vi.fn();
		const props = show({ match: { ...matchWords, summary: "Dark mode for drills", onjoin } });
		expect(q("[data-slot=notice]")!.textContent).toContain(matchWords.text);
		expect(q("[data-slot=report-match-summary]")!.textContent).toBe("Dark mode for drills");
		expect([joinButton()!.textContent, send()!.textContent]).toEqual(["Me too", "Send mine anyway"]);
		for (const button of [joinButton()!, send()!]) {
			const about = button.getAttribute("aria-describedby")!.split(" ").map((id) => document.getElementById(id)!.textContent);
			expect(about.join()).toContain(matchWords.text);
			expect(about.join()).toContain(words.hint);
		}
		type(title(), " Mic stops ");
		joinButton()!.click();
		expect(onjoin).toHaveBeenCalledExactlyOnceWith({ ...draft, title: "Mic stops" });
		expect(props.onsend).not.toHaveBeenCalled();
		send()!.click();
		expect(props.onsend).toHaveBeenCalledExactlyOnceWith({ ...draft, title: "Mic stops" });
		expect(onjoin).toHaveBeenCalledTimes(1);
	});

	it.each([
		["join", "Sending…", "Send mine anyway"],
		["send", "Me too", "Sending…"],
	])("after %s, only that button says it is sending, and it gets the focus back on a failure", (which, joinText, sendText) => {
		const props = show({ match: { ...matchWords, onjoin: vi.fn() } });
		const button = () => q<HTMLButtonElement>(`[data-report=${which}]`)!;
		button().focus();
		button().click();
		props.status = "sending";
		flushSync();
		expect([joinButton()!.textContent, send()!.textContent]).toEqual([joinText, sendText]);
		expect([joinButton()!.disabled, send()!.disabled]).toEqual([true, true]);
		button().blur();
		props.status = "failed";
		flushSync();
		expect(document.activeElement).toBe(button());
	});

	it("moves the focus from the join button to Send when the match goes away, and leaves it elsewhere", async () => {
		const props = show({ status: "failed", match: { ...matchWords, onjoin: vi.fn() } }) as Record<string, unknown>;
		q("[data-report=join]")!.focus();
		props.match = undefined;
		flushSync();
		await vi.waitFor(() => expect(document.activeElement).toBe(send()));

		props.match = { ...matchWords, onjoin: vi.fn() };
		flushSync();
		title().focus();
		props.match = undefined;
		flushSync();
		await Promise.resolve();
		expect(document.activeElement).toBe(title());
	});
	it("shows no match and no join button without one, and none once sent", () => {
		show();
		expect(q("[data-slot=notice]")).toBeNull();
		expect(joinButton()).toBeNull();
		unmount(app!);
		show({ status: "sent", match: { ...matchWords, onjoin: vi.fn() } });
		expect(document.querySelectorAll("button, [data-slot=notice]")).toHaveLength(0);
	});

	it("offers to add more only once sent", () => {
		const addMore = { label: "Add more", onclick: vi.fn() };
		const props = show({ addMore });
		expect(q("[data-report=add-more]")).toBeNull();
		props.status = "sent";
		flushSync();
		expect(statusLine().textContent).toBe(words.sentText);
		q("[data-report=add-more]")!.click();
		expect(addMore.onclick).toHaveBeenCalledTimes(1);
	});

	it("shows every string as text", () => {
		const hostile = "<img src=x onerror=alert(1)> <script>alert(1)</script>";
		const all = Object.fromEntries(Object.keys(words).map((k) => [k, hostile]));
		for (const status of ["draft", "failed", "limited", "sent"]) {
			show({ ...all, reporter: hostile, status, report: { kind: "defect", title: hostile, details: hostile },
				match: { text: hostile, summary: hostile, joinLabel: hostile, sendLabel: hostile, onjoin: vi.fn() }, addMore: { label: hostile, onclick: vi.fn() } });
			expect(document.querySelectorAll("img, script")).toHaveLength(0);
			expect(document.body.textContent).toContain(hostile);
			unmount(app!);
			app = undefined;
		}
	});
});

describe("ReportAdditionCard", () => {
	const addition = {
		title: "Add to your report",
		subject: "The microphone stops",
		noteLabel: "Note",
		hint: "What a picture shows goes along.",
		sendLabel: "Send",
		sendingLabel: "Sending…",
		cancelLabel: "Cancel",
		sentText: "Added.",
		failedText: "Couldn't add it.",
		limitedText: "You've added 10 times today.",
		closedText: "This report is closed.",
		newReportLabel: "Send a new report",
		picturesLabel: "Pictures",
		removePictureLabel: (p: { label: string }) => `Remove ${p.label}`,
		addPicturesLabel: "Add pictures",
	};
	const picture = (n: number) => ({ id: `p${n}`, src: `/media/${n}.png`, label: `Picture ${n}` });
	const note = () => q<HTMLTextAreaElement>("[name=report-note]")!;
	const addPictures = () => q<HTMLButtonElement>("[data-report=add-pictures]")!;

	function showAddition(more: Record<string, unknown> = {}) {
		const props = $state({
			...addition,
			status: "draft",
			pictures: [] as ReturnType<typeof picture>[],
			onremovepicture: vi.fn((id: string) => (props.pictures = props.pictures.filter((p) => p.id !== id))),
			onaddpictures: vi.fn(),
			onsend: vi.fn(),
			onnewreport: vi.fn(),
			oncancel: vi.fn(),
			...more,
		});
		app = mount(ReportAdditionCard as never, { target: document.body, props } as never);
		flushSync();
		return props;
	}

	it("names its fields, says which report it goes to and takes no focus", () => {
		showAddition();
		const card = q("[data-slot=report-addition-card]")!;
		expect(document.getElementById(card.getAttribute("aria-labelledby")!)!.textContent).toBe(addition.title);
		expect(q("[data-slot=report-addition-subject]")!.textContent).toBe(addition.subject);
		expect(q(`label[for="${note().id}"]`)!.textContent).toBe("Note");
		expect(note().maxLength).toBe(REPORT_NOTE_MAX);
		expect(document.activeElement).toBe(document.body);
	});

	it("sends a note, a picture or both, and nothing when empty", () => {
		const props = showAddition();
		expect(send()!.disabled).toBe(true);
		type(note(), "  \n ");
		expect(send()!.disabled).toBe(true);
		type(note(), " Also on Android. ");
		send()!.click();
		expect(props.onsend).toHaveBeenLastCalledWith("Also on Android.");
		type(note(), " ");
		props.pictures = [picture(1)];
		flushSync();
		send()!.click();
		expect(props.onsend).toHaveBeenLastCalledWith("");
		cancel()!.click();
		expect(props.oncancel).toHaveBeenCalledTimes(1);
	});

	it("gives the picked files that fit, and stops at four pictures", () => {
		const props = showAddition({ pictures: [picture(1), picture(2)] });
		const input = q<HTMLInputElement>("input[type=file]")!;
		expect(input.accept).toBe("image/png,image/jpeg,image/webp");
		const opened = vi.spyOn(input, "click").mockImplementation(() => {});
		addPictures().click();
		expect(opened).toHaveBeenCalledTimes(1);
		const files = [1, 2, 3].map((n) => new File(["x"], `${n}.png`, { type: "image/png" }));
		Object.defineProperty(input, "files", { value: files });
		input.dispatchEvent(new Event("change", { bubbles: true }));
		expect(props.onaddpictures).toHaveBeenCalledExactlyOnceWith(files.slice(0, 2));
		props.pictures = [1, 2, 3, 4].map(picture);
		flushSync();
		expect(addPictures().disabled).toBe(true);
	});

	it("moves the focus on when a picture goes, to the heading when nothing is left to send", () => {
		showAddition({ pictures: [picture(1), picture(2)] });
		for (const next of ["Remove Picture 2", addition.title]) {
			const button = q<HTMLButtonElement>("[data-report=remove-picture]")!;
			button.focus();
			button.click();
			flushSync();
			expect(document.activeElement!.getAttribute("aria-label") ?? document.activeElement!.textContent).toBe(next);
		}
	});

	it("has no picture button where the product takes none", () => {
		showAddition({ addPicturesLabel: undefined, onaddpictures: undefined });
		expect(addPictures()).toBeNull();
		expect(q("input[type=file]")).toBeNull();
	});

	it("locks everything while sending", () => {
		const props = showAddition({ status: "sending", note: "x", pictures: [picture(1)] });
		expect(send()!.textContent).toBe("Sending…");
		expect([...document.querySelectorAll<HTMLButtonElement>("button, textarea")].every((el) => el.disabled)).toBe(true);
		send()!.click();
		expect(props.onsend).not.toHaveBeenCalled();
	});

	it.each([
		["failed", "error", addition.failedText],
		["limited", "warning", addition.limitedText],
		["closed", "warning", addition.closedText],
	])("%s keeps the note, says why and gives the focus back", (status, tone, text) => {
		const props = showAddition({ note: "Also on Android." });
		const button = send()!;
		button.focus();
		button.click();
		props.status = "sending";
		flushSync();
		button.blur();
		props.status = status;
		flushSync();
		expect(q("[data-slot=notice]")!.dataset.tone).toBe(tone);
		expect(q("[data-slot=notice]")!.textContent!.trim()).toBe(text);
		expect(note().value).toBe("Also on Android.");
		expect(document.activeElement).toBe(button);
	});

	it("once closed, takes the note to a new report instead of sending it", () => {
		const props = showAddition({ status: "closed", note: "Also on Android." });
		expect(send()).toBeNull();
		const button = q("[data-report=new-report]")!;
		expect(button.textContent).toBe(addition.newReportLabel);
		button.click();
		expect(props.onnewreport).toHaveBeenCalledExactlyOnceWith("Also on Android.");
		expect(props.onsend).not.toHaveBeenCalled();
	});

	it("tries a new report that failed again as a new report, and gives the focus back", () => {
		const props = showAddition({ status: "closed", note: "Also on Android." });
		const button = () => q<HTMLButtonElement>("[data-report=new-report]")!;
		for (const answer of ["failed", "limited"]) {
			button().focus();
			button().click();
			props.status = "sending";
			flushSync();
			// A browser drops the focus of a button that is disabled; jsdom does not.
			(document.activeElement as HTMLElement).blur();
			props.status = answer;
			flushSync();
			expect(button().textContent).toBe(addition.newReportLabel);
			expect(document.activeElement).toBe(button());
			expect(note().value).toBe("Also on Android.");
		}
		expect(props.onnewreport).toHaveBeenCalledTimes(2);
		expect(props.onsend).not.toHaveBeenCalled();
		props.status = "draft";
		flushSync();
		expect(send()!.textContent).toBe(addition.sendLabel);
	});

	it("once sent, says so and focuses the heading", () => {
		const props = showAddition({ note: "x" });
		send()!.click();
		props.status = "sent";
		flushSync();
		expect(statusLine().textContent).toBe(addition.sentText);
		expect(document.querySelectorAll("button, input, textarea")).toHaveLength(0);
		expect(document.activeElement).toBe(q("h3"));
	});

	it("shows every string as text", () => {
		const hostile = "<img src=x onerror=alert(1)>";
		const all = Object.fromEntries(Object.keys(addition).map((k) => [k, k === "removePictureLabel" ? () => hostile : hostile]));
		for (const status of ["draft", "closed", "sent"]) {
			showAddition({ ...all, note: hostile, status });
			expect(document.querySelectorAll("img, script")).toHaveLength(0);
			expect(document.body.textContent).toContain(hostile);
			unmount(app!);
			app = undefined;
		}
	});
});

describe("pasting a picture", () => {
	const png = (name = "image.png") => new File(["x"], name, { type: "image/png" });
	/** Pastes at `target` and says whether the browser may still paste by itself. */
	function paste(target: EventTarget, files: File[], texts: Record<string, string> = {}) {
		const event = new Event("paste", { bubbles: true, cancelable: true });
		const clipboardData = { files, types: [...Object.keys(texts), ...(files.length ? ["Files"] : [])], getData: (type: string) => texts[type] ?? "" };
		return target.dispatchEvent(Object.assign(event, { clipboardData }));
	}
	const pictureProps = (more = {}) => ({
		pictures: [],
		picturesLabel: "Pictures",
		removePictureLabel: () => "Remove",
		onremovepicture: vi.fn(),
		addPicturesLabel: "Add pictures",
		pastePicturesHint: "or paste a screenshot",
		onaddpictures: vi.fn(),
		...more,
	});
	const some = (n: number) => Array.from({ length: n }, (_, i) => ({ id: `${i}`, src: "/p.png", label: `Picture ${i + 1}` }));
	const note = { title: "Add more", subject: "The microphone stops", noteLabel: "Note", closedText: "Closed.", newReportLabel: "New report", onnewreport: vi.fn() };
	/** A second card on the page, taken away with it. */
	let second: Record<string, unknown> | undefined;
	afterEach(() => {
		if (second) unmount(second);
		second = undefined;
	});
	function showAddition(more = {}) {
		const target = document.body.appendChild(document.createElement("div"));
		second = mount(ReportAdditionCard as never, { target, props: { ...words, ...note, onsend: vi.fn(), oncancel: vi.fn(), ...more } } as never);
		flushSync();
	}
	const noteField = () => q("[name=report-note]")!;

	it("adds it from a text field of the card, or with the focus nowhere, and says that it works", () => {
		const props = show(pictureProps()) as unknown as { onaddpictures: ReturnType<typeof vi.fn> };
		expect(q("[data-slot=report-paste-hint]")!.textContent).toBe("or paste a screenshot");
		const file = png();
		expect(paste(details(), [file])).toBe(false);
		expect(paste(document.body, [file])).toBe(false);
		expect(props.onaddpictures.mock.calls).toEqual([[[file]], [[file]]]);
	});

	it("adds it to the card for adding to a report too", () => {
		const onaddpictures = vi.fn();
		showAddition(pictureProps({ onaddpictures }));
		expect(paste(noteField(), [png()])).toBe(false);
		expect(onaddpictures).toHaveBeenCalledTimes(1);
	});

	it("leaves text to the field, also when it comes with a picture of itself", () => {
		const props = show(pictureProps()) as unknown as { onaddpictures: ReturnType<typeof vi.fn> };
		expect(paste(details(), [], { "text/plain": "hello" })).toBe(true);
		expect(paste(details(), [png()], { "text/plain": "a\tb", "text/html": "<table></table>" })).toBe(true);
		expect(props.onaddpictures).not.toHaveBeenCalled();
		// A picture copied from a web page has markup and no text; a copied file has its name as text.
		expect(paste(details(), [png()], { "text/html": "<img>" })).toBe(false);
		expect(paste(details(), [png()], { "text/plain": "shot.png" })).toBe(false);
		expect(props.onaddpictures).toHaveBeenCalledTimes(2);
	});

	it("takes no more than there is room for, no other files, and nothing while sending", () => {
		const props = show(pictureProps({ pictures: some(3) })) as unknown as { onaddpictures: ReturnType<typeof vi.fn>; status: string };
		const files = [png("a.png"), png("b.png")];
		expect(paste(details(), [new File(["x"], "a.pdf", { type: "application/pdf" })])).toBe(true);
		paste(details(), files);
		expect(props.onaddpictures).toHaveBeenCalledExactlyOnceWith([files[0]]);
		props.status = "sending";
		flushSync();
		paste(document.body, files);
		expect(props.onaddpictures).toHaveBeenCalledTimes(1);
	});

	it("takes nothing from another field, and with two cards only what is pasted in one", () => {
		const props = show(pictureProps()) as unknown as { onaddpictures: ReturnType<typeof vi.fn> };
		const other = document.body.appendChild(document.createElement("textarea"));
		expect(paste(other, [png()])).toBe(true);
		const onaddpictures = vi.fn();
		showAddition(pictureProps({ onaddpictures }));
		expect(paste(document.body, [png()])).toBe(true);
		expect(props.onaddpictures).not.toHaveBeenCalled();
		paste(noteField(), [png()]);
		expect([props.onaddpictures.mock.calls.length, onaddpictures.mock.calls.length]).toEqual([0, 1]);
	});

	it("doesn't offer it once the card is full", () => {
		show(pictureProps({ pictures: some(4) }));
		expect(q("[data-slot=report-paste-hint]")).toBeNull();
	});

	it("does nothing on a card that takes no pictures", () => {
		show();
		expect(paste(details(), [png()])).toBe(true);
		expect(q("[data-slot=report-paste-hint]")).toBeNull();
	});
});
