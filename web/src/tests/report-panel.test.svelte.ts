// The report button, its panel and "My reports".
import { createRawSnippet, flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ReportButton, ReportList, ReportPanel, type SentReport } from "../lib/components/report-panel/index.js";

const wait = (ms = 0) => new Promise((r) => setTimeout(r, ms));
const settle = async () => {
	await wait();
	await tick();
	flushSync();
};
const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const all = (s: string) => [...document.querySelectorAll<HTMLElement>(s)];

let app: Record<string, unknown> | undefined;
beforeEach(() => {
	let n = 0;
	URL.createObjectURL = vi.fn(() => `blob:p${++n}`);
	URL.revokeObjectURL = vi.fn();
});
afterEach(async () => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	await wait(30);
});

/** A promise the test settles. */
function later<T>() {
	let resolve!: (v: T) => void, reject!: (e: unknown) => void;
	const promise = new Promise<T>((a, b) => ((resolve = a), (reject = b)));
	return { promise, resolve, reject };
}

const report = (id: number, more: Partial<SentReport> = {}): SentReport => ({
	id,
	kind: "defect",
	title: `Report ${id}`,
	details: `Details ${id}`,
	createdAt: `2026-12-${String(id).padStart(2, "0")}T00:00:00Z`,
	...more,
});
const listWords = {
	formatDate: (iso: string) => iso.slice(0, 10),
	defectLabel: "Problem",
	requirementLabel: "Idea",
	loadingText: "Loading reports",
	emptyText: "No reports yet.",
	failedText: "Couldn't load your reports.",
	retryLabel: "Try again",
	olderLabel: "Show older reports",
};
const formWords = {
	title: "What went wrong?",
	kindLabel: "Kind",
	defectLabel: "Problem",
	requirementLabel: "Idea",
	titleLabel: "Title",
	detailsLabel: "Details",
	hint: "No passwords.",
	sendLabel: "Send",
	sendingLabel: "Sending…",
	cancelLabel: "Cancel",
	sentText: "Sent. Thank you!",
	failedText: "Couldn't send it.",
	limitedText: "10 reports today.",
};
const pictureWords = {
	addLabel: "Add pictures",
	listLabel: "Pictures",
	pictureLabel: (n: number) => `Picture ${n}`,
	removeLabel: (p: { label: string }) => `Remove ${p.label}`,
	uploadingText: "Uploading…",
	failedText: "Not uploaded",
	retryLabel: "Try again",
};

describe("ReportButton", () => {
	it("is a named button that only calls the product, and takes the focus for the way back", () => {
		const onclick = vi.fn();
		app = mount(ReportButton, { target: document.body, props: { label: "Report a problem", onclick, "data-testid": "x" } as never });
		const button = q<HTMLButtonElement>("button")!;
		expect([button.type, button.getAttribute("aria-label"), button.title, button.dataset.testid]).toEqual(["button", "Report a problem", "Report a problem", "x"]);
		expect(button.getAttribute("aria-haspopup")).toBe("dialog");
		button.click();
		expect(onclick).toHaveBeenCalledExactlyOnceWith();
		expect(document.activeElement).toBe(button);
	});
});

describe("ReportList", () => {
	const show = (load: unknown, more = {}) => (app = mount(ReportList, { target: document.body, props: { ...listWords, load, ...more } as never }));

	const rows = () => all("li[data-report-id]");
	const toggle = (id: number) => q(`[data-report-id='${id}'] [data-report=toggle]`)!;
	function press(id: number) {
		toggle(id).click();
		flushSync();
	}

	it("loads the first page once, and shows each report as a row with its title, kind and date", async () => {
		const load = vi.fn(async () => ({ reports: [report(2, { kind: "requirement", title: "<b>x</b>", details: "a\nb" }), report(1)], hasMore: false }));
		show(load);
		expect(q("[role=status]")!.textContent).toContain("Loading reports");
		await settle();
		expect(load).toHaveBeenCalledExactlyOnceWith(undefined);
		const [first, second] = all("li");
		expect(first.querySelector("h3")!.textContent!.trim().replace(/\s+/g, " ")).toBe("<b>x</b> Idea · 2026-12-02");
		expect(first.querySelector("time")!.dateTime).toBe("2026-12-02T00:00:00Z");
		expect(first.textContent).not.toContain("a\nb");
		expect(second.textContent).toContain("Problem · 2026-12-01");
		expect(q("[data-report=older]")).toBeNull();
		expect(document.activeElement).toBe(document.body);
	});

	it("opens a report in place and folds it again, several at a time", async () => {
		show(async () => ({ reports: [report(2, { details: "a\n<b>b</b>" }), report(1)], hasMore: false }), { level: 2 });
		await settle();
		const button = toggle(2);
		const title = button.querySelector("span span")!;
		expect([title.textContent, title.classList.contains("truncate")]).toEqual(["Report 2", true]);
		expect([button.tagName, button.parentElement!.tagName, button.getAttribute("aria-expanded")]).toEqual(["BUTTON", "H2", "false"]);
		press(2);
		press(1);
		expect([toggle(2), toggle(1)].map((b) => b.getAttribute("aria-expanded"))).toEqual(["true", "true"]);
		const content = document.getElementById(button.getAttribute("aria-controls")!)!;
		expect(rows()[0].contains(content)).toBe(true);
		expect(content.hidden).toBe(false);
		expect(title.classList.contains("truncate")).toBe(false);
		expect(content.querySelector("p")!.textContent).toBe("a\n<b>b</b>");
		expect(q("[data-slot=report-actions]")).toBeNull(); // the product gave none
		press(2);
		expect(button.getAttribute("aria-expanded")).toBe("false");
		expect(content.hidden).toBe(true);
		expect(title.classList.contains("truncate")).toBe(true);
		expect(toggle(1).getAttribute("aria-expanded")).toBe("true");
	});

	it("shows what was added later under a report's text, with its date and pictures, and after a reload what was just added", async () => {
		let again!: () => Promise<void>;
		const actions = createRawSnippet((_: () => SentReport, reload: () => () => Promise<void>) => ({
			render: () => `<span></span>`,
			setup: () => void (again = reload()),
		}));
		const added = { note: "Also\n<b>here</b>", createdAt: "2026-12-05T00:00:00Z" };
		const load = vi
			.fn()
			.mockResolvedValueOnce({ reports: [report(1, { additions: [added] })], hasMore: false })
			.mockResolvedValueOnce({ reports: [report(1, { additions: [added, { note: "", createdAt: "2026-12-06T00:00:00Z", pictures: 2 }] })], hasMore: false });
		show(load, { actions, additions: { listLabel: "Added later", addedLabel: (d: string) => `Added on ${d}`, picturesLabel: (n: number) => `${n} pictures` } });
		await settle();
		expect(document.body.textContent).not.toContain("Added on");
		press(1);
		const items = () => all("[data-slot=sent-additions] li");
		expect(q("[data-slot=sent-additions]")!.getAttribute("aria-label")).toBe("Added later");
		expect(items().map((li) => [...li.querySelectorAll("p")].map((p) => p.textContent!.trim()))).toEqual([["Added on 2026-12-05", added.note]]);
		expect(items()[0].querySelector("time")!.dateTime).toBe(added.createdAt);
		await again();
		await settle();
		expect(rows()[0].dataset.state).toBe("open");
		expect(items().map((li) => [...li.querySelectorAll("p")].map((p) => p.textContent!.trim()))[1]).toEqual(["Added on 2026-12-06 · 2 pictures"]);
	});

	it("shows an addition's pictures under its note, and only with the words for pictures", async () => {
		const picture = (id: string) => ({ id, src: `/pictures/${id}`, label: `Picture ${id}` });
		const load = async () => ({
			reports: [report(1, { pictures: [picture("a")], additions: [{ note: "More", createdAt: "2026-12-05T00:00:00Z", pictures: 3, pictureList: [picture("b"), picture("c")] }] })],
			hasMore: false,
		});
		const additions = { listLabel: "Added later", addedLabel: (d: string) => `Added on ${d}`, picturesLabel: (n: number) => `${n} pictures` };
		show(load, { additions, pictures: { listLabel: "Pictures", openLabel: (p: { label: string }) => `Open ${p.label}`, goneText: "Gone" } });
		await settle();
		press(1);
		const added = q("[data-slot=sent-additions] > li")!;
		const names = (root: Element) => [...root.querySelectorAll("[data-slot=sent-picture]")].map((b) => b.getAttribute("aria-label"));
		expect(names(added)).toEqual(["Open Picture b", "Open Picture c"]);
		expect(names(document.body)).toEqual(["Open Picture a", "Open Picture b", "Open Picture c"]);
		expect(added.querySelector("[data-slot=sent-pictures]")!.getAttribute("aria-label")).toBe("Pictures");
		expect(added.textContent).toContain("3 pictures"); // one of them has no copy
		unmount(app!);
		app = undefined;

		show(load, { additions });
		await settle();
		press(1);
		expect(q("[data-slot=sent-additions]")!.textContent).toContain("3 pictures");
		expect(q("[data-slot=sent-picture]")).toBeNull();
	});

	it("shows no additions without the words for them, or without any", async () => {
		show(async () => ({ reports: [report(1, { additions: [{ note: "More", createdAt: "2026-12-05T00:00:00Z" }] })], hasMore: false }));
		await settle();
		press(1);
		expect(q("[data-slot=sent-additions]")).toBeNull();
		expect(document.body.textContent).not.toContain("More");
	});

	it("makes a report's actions when it is first opened, and keeps what was typed while it is folded and after a reload", async () => {
		let again!: () => Promise<void>;
		const made = vi.fn();
		const actions = createRawSnippet((r: () => SentReport, reload: () => () => Promise<void>) => ({
			render: () => `<textarea data-form="${r().id}"></textarea>`,
			setup: () => {
				made(r().id);
				again = reload();
			},
		}));
		const load = vi
			.fn()
			.mockResolvedValueOnce({ reports: [report(3), report(2), report(1)], hasMore: false })
			.mockResolvedValueOnce({ reports: [report(4), report(2, { title: "Changed" }), report(1)], hasMore: false });
		show(load, { actions });
		await settle();
		expect(made).not.toHaveBeenCalled();
		press(3);
		press(2);
		q<HTMLTextAreaElement>("[data-form='2']")!.value = "half a thought";
		press(2);
		press(2);
		expect(q<HTMLTextAreaElement>("[data-form='2']")!.value).toBe("half a thought");
		await again();
		await settle();
		expect(rows().map((li) => [li.dataset.reportId, li.dataset.state])).toEqual([["4", "closed"], ["2", "open"], ["1", "closed"]]);
		expect(toggle(2).textContent).toContain("Changed");
		expect(q<HTMLTextAreaElement>("[data-form='2']")!.value).toBe("half a thought");
		expect(made.mock.calls).toEqual([[3], [2]]);
	});

	it("says when there are none", async () => {
		show(async () => ({ reports: [], hasMore: false }));
		await settle();
		expect(q("[data-slot=empty-state]")!.textContent).toContain("No reports yet.");
	});

	it("says when it failed, and Try again loads it", async () => {
		const load = vi.fn().mockRejectedValueOnce(new Error("secret")).mockResolvedValue({ reports: [report(1)], hasMore: false });
		show(load);
		await settle();
		expect(document.body.textContent).toContain("Couldn't load your reports.");
		expect(document.body.textContent).not.toContain("secret");
		q("button")!.focus();
		q("button")!.click();
		await settle();
		expect(all("li")).toHaveLength(1);
		expect(document.activeElement).toBe(q("[data-slot=report-list]"));
	});

	it("shows older reports after the last one, once per press, and moves the focus to the first of them", async () => {
		const next = later<unknown>();
		const load = vi.fn().mockResolvedValueOnce({ reports: [report(5), report(4)], hasMore: true }).mockReturnValueOnce(next.promise);
		show(load);
		await settle();
		q("[data-report=older]")!.click();
		q("[data-report=older]")!.click();
		flushSync();
		expect(load).toHaveBeenCalledTimes(2);
		expect(load.mock.lastCall).toEqual([report(4)]);
		expect(q("[data-report=older]")!.getAttribute("aria-busy")).toBe("true");
		next.resolve({ reports: [report(4), report(3)], hasMore: false });
		await settle();
		expect(all("li").map((li) => li.dataset.reportId)).toEqual(["5", "4", "3"]);
		expect(document.activeElement).toBe(toggle(3));
		expect(q("[data-report=older]")).toBeNull();
	});

	it("keeps the list and the button when older ones fail to load", async () => {
		const load = vi.fn().mockResolvedValueOnce({ reports: [report(5)], hasMore: true }).mockRejectedValueOnce(0).mockResolvedValueOnce({ reports: [report(4)], hasMore: false });
		show(load);
		await settle();
		q("[data-report=older]")!.click();
		await settle();
		expect(q("[data-slot=notice]")!.textContent).toContain("Couldn't load your reports.");
		expect(all("li")).toHaveLength(1);
		q("[data-report=older]")!.click();
		await settle();
		expect(all("li")).toHaveLength(2);
		expect(q("[data-slot=notice]")).toBeNull();
	});

	it("shows a report's pictures, opens one larger, and says when one is gone", async () => {
		const pictures = [1, 2].map((n) => ({ id: String(n), src: `/p/${n}`, label: `Picture ${n}` }));
		const load = async () => ({ reports: [report(2, { pictures }), report(1)], hasMore: false });
		show(load, { pictures: { listLabel: "Pictures", openLabel: (p: { label: string }) => `Open ${p.label}`, goneText: "No longer available" } });
		await settle();
		expect(q("img")).toBeNull(); // nothing loads before the report is opened
		press(2);
		press(1);
		expect(all("[data-slot=sent-pictures]")).toHaveLength(1);
		expect(q("[data-slot=sent-pictures]")!.getAttribute("aria-label")).toBe("Pictures");
		const tiles = all("[data-slot=sent-picture]");
		expect(tiles.map((t) => [t.getAttribute("aria-label"), t.dataset.status, t.getAttribute("aria-busy")])).toEqual([
			["Open Picture 1", "loading", "true"],
			["Open Picture 2", "loading", "true"],
		]);
		tiles[0].querySelector("img")!.dispatchEvent(new Event("load"));
		tiles[1].querySelector("img")!.dispatchEvent(new Event("error"));
		flushSync();
		expect(tiles[0].dataset.status).toBe("shown");
		const gone = q("[data-slot=sent-picture][data-status=gone]")!;
		expect(gone.tagName).toBe("DIV");
		expect(gone.textContent).toMatch(/Picture 2\s*No longer available/);
		tiles[0].click();
		await settle();
		expect(q<HTMLImageElement>("[role=dialog] img")!.alt).toBe("Picture 1");
		expect(q("[role=dialog]")!.textContent).toContain("Picture 1");
	});

	it("leaves the pictures out without the words for them", async () => {
		show(async () => ({ reports: [report(1, { pictures: [{ id: "1", src: "/p/1", label: "Picture 1" }] })], hasMore: false }));
		await settle();
		press(1);
		expect(q("img")).toBeNull();
	});

	it("gives each report room for the product's actions, with a reload that drops a late older page", async () => {
		const late = later<unknown>();
		const load = vi
			.fn()
			.mockResolvedValueOnce({ reports: [report(2), report(1)], hasMore: true })
			.mockReturnValueOnce(late.promise)
			.mockResolvedValueOnce({ reports: [report(1)], hasMore: false });
		const actions = createRawSnippet((r: () => SentReport, reload: () => () => Promise<void>) => ({
			render: () => `<button data-delete="${r().id}">Delete</button>`,
			setup: (el: Element) => el.addEventListener("click", () => void reload()()),
		}));
		show(load, { actions });
		await settle();
		q("[data-report=older]")!.click();
		press(2);
		q("[data-delete='2']")!.click();
		await settle();
		late.resolve({ reports: [report(0)], hasMore: false });
		await settle();
		expect(all("li").map((li) => li.dataset.reportId)).toEqual(["1"]);
	});

	it("keeps a reload's answer when older ones are asked for while it runs", async () => {
		const again = later<unknown>();
		const load = vi
			.fn()
			.mockResolvedValueOnce({ reports: [report(3), report(2)], hasMore: true })
			.mockReturnValueOnce(again.promise)
			.mockResolvedValue({ reports: [report(1)], hasMore: false });
		const actions = createRawSnippet((r: () => SentReport, reload: () => () => Promise<void>) => ({
			render: () => `<button data-delete="${r().id}">Delete</button>`,
			setup: (el: Element) => el.addEventListener("click", () => void reload()()),
		}));
		show(load, { actions });
		await settle();
		press(3);
		q("[data-delete='3']")!.click();
		await settle();
		q("[data-report=older]")!.click();
		await settle();
		expect(load).toHaveBeenCalledTimes(2);
		again.resolve({ reports: [report(2)], hasMore: true });
		await settle();
		expect(all("li").map((li) => li.dataset.reportId)).toEqual(["2"]);
		q("[data-report=older]")!.click();
		await settle();
		expect(all("li").map((li) => li.dataset.reportId)).toEqual(["2", "1"]);
	});
});

describe("ReportPanel", () => {
	const title = () => q<HTMLInputElement>("[name=report-title]")!;
	const details = () => q<HTMLTextAreaElement>("[name=report-details]")!;
	const send = () => q<HTMLButtonElement>("[data-report=send]")!;
	const tabs = () => all("[role=tab]");
	const tile = () => q("[data-slot=report-picture-upload]");
	function type(field: HTMLInputElement | HTMLTextAreaElement, value: string) {
		field.value = value;
		field.dispatchEvent(new Event("input", { bubbles: true }));
		flushSync();
	}
	function fill() {
		type(title(), "Mic stops");
		type(details(), "After one word");
	}
	function pick(...names: string[]) {
		const input = q<HTMLInputElement>("input[type=file]")!;
		Object.defineProperty(input, "files", { configurable: true, value: names.map((n) => new File(["x"], n, { type: "image/png" })) });
		input.dispatchEvent(new Event("change", { bubbles: true }));
		flushSync();
	}
	async function show(form: Record<string, unknown> = {}, list: Record<string, unknown> = {}) {
		const props = $state({
			open: true,
			title: "Report",
			formLabel: "New report",
			listLabel: "My reports",
			form: { ...formWords, onsend: vi.fn(async () => "sent"), ...form },
			list: { ...listWords, load: vi.fn(async () => ({ reports: [report(1)], hasMore: false })), ...list },
		});
		app = mount(ReportPanel, { target: document.body, props: props as never });
		// The sheet takes the focus a frame after it opens.
		await vi.waitFor(() => expect(q("[data-report-panel]")!.contains(document.activeElement)).toBe(true));
		flushSync();
		return props;
	}
	async function toggle(props: { open: boolean }, open: boolean) {
		props.open = open;
		flushSync();
		await vi.waitFor(() => expect(!!q("[data-report-panel]")).toBe(open));
		await settle();
	}

	it("opens on an empty form, without loading the list or offering pictures", async () => {
		const props = await show();
		const dialog = q("[role=dialog]")!;
		expect(document.getElementById(dialog.getAttribute("aria-labelledby")!)!.textContent).toBe("Report");
		expect(tabs().map((t) => [t.textContent, t.getAttribute("aria-selected")])).toEqual([["New report", "true"], ["My reports", "false"]]);
		expect([title().value, details().value, send().disabled]).toEqual(["", "", true]);
		expect(q("[data-report=add-pictures]")).toBeNull();
		expect(props.list.load).not.toHaveBeenCalled();
	});

	it("sends the report under one id on every try, and starts empty after a sent one", async () => {
		const onsend = vi.fn().mockRejectedValueOnce(new Error()).mockResolvedValueOnce("limited").mockResolvedValue("sent");
		const props = await show({ onsend });
		fill();
		send().click();
		await settle();
		expect(q("[data-slot=notice]")!.textContent).toContain("Couldn't send it.");
		send().click();
		await settle();
		expect(q("[data-slot=notice]")!.textContent).toContain("10 reports today.");
		send().click();
		await settle();
		expect(q("[data-slot=report-status]")!.textContent).toBe("Sent. Thank you!");
		const sent = onsend.mock.calls.map(([r]) => r);
		expect(sent[0]).toEqual({ kind: "defect", title: "Mic stops", details: "After one word", id: expect.any(String), pictures: [] });
		expect(sent[0].id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
		expect(new Set(sent.map((r) => r.id)).size).toBe(1);
		await toggle(props, false);
		await toggle(props, true);
		expect(title().value).toBe("");
		fill();
		send().click();
		await settle();
		expect(onsend.mock.lastCall![0].id).not.toBe(sent[0].id);
	});

	it("keeps what was typed while it is closed, and Cancel drops it", async () => {
		const props = await show();
		fill();
		q("[data-report-kind=requirement]")!.click();
		flushSync();
		await toggle(props, false);
		await toggle(props, true);
		expect([title().value, details().value]).toEqual(["Mic stops", "After one word"]);
		expect(q("[data-report-kind=requirement]")!.getAttribute("aria-checked")).toBe("true");
		q("[data-report=cancel]")!.click();
		flushSync();
		await vi.waitFor(() => expect(q("[data-report-panel]")).toBeNull());
		await toggle(props, true);
		expect(title().value).toBe("");
	});

	it("loads My reports each time it is shown, and gives a fresh form after a sent one", async () => {
		const props = await show();
		fill();
		tabs()[1].click();
		await settle();
		expect(all("[data-report-id]")).toHaveLength(1);
		tabs()[0].click();
		await settle();
		expect(title().value).toBe("Mic stops");
		send().click();
		await settle();
		tabs()[1].click();
		await settle();
		expect(props.list.load).toHaveBeenCalledTimes(2);
		tabs()[0].click();
		await settle();
		expect(title().value).toBe("");
	});

	it("uploads pictures with progress, and Send waits for them", async () => {
		const up = later<string>();
		const upload = vi.fn((_file: File, _o: { onprogress: (n: number) => void; signal: AbortSignal }) => up.promise);
		const props = await show({ pictures: { ...pictureWords, upload } });
		fill();
		pick("a.png");
		expect(upload.mock.calls[0][0].name).toBe("a.png");
		expect(q<HTMLImageElement>("[data-slot=report-pictures] img")!.alt).toBe("Picture 1");
		expect(tile()!.textContent).toContain("Uploading…");
		expect(q("[role=progressbar]")!.hasAttribute("aria-valuenow")).toBe(false);
		upload.mock.calls[0][1].onprogress(41.7);
		flushSync();
		expect(q("[role=progressbar]")!.getAttribute("aria-valuenow")).toBe("42");
		expect(send().disabled).toBe(true);
		up.resolve("lib-7");
		await settle();
		expect(tile()).toBeNull();
		send().click();
		await settle();
		expect(props.form.onsend).toHaveBeenCalledWith(expect.objectContaining({ pictures: ["lib-7"] }));
	});

	it("shows a failed picture with Try again, and says so to a screen reader", async () => {
		const upload = vi.fn().mockRejectedValueOnce(new Error("secret")).mockResolvedValue("lib-1");
		await show({ pictures: { ...pictureWords, upload } });
		fill();
		pick("a.png");
		await settle();
		expect(tile()!.textContent).toContain("Not uploaded");
		expect(document.body.textContent).not.toContain("secret");
		expect(all("p[role=status]").map((p) => p.textContent)).toContain("Picture 1: Not uploaded");
		expect(send().disabled).toBe(true);
		const retry = q("[data-report=retry-picture]")!;
		expect(retry.getAttribute("aria-label")).toBe("Try again: Picture 1");
		retry.click();
		await settle();
		expect(upload).toHaveBeenCalledTimes(2);
		expect(document.activeElement).toBe(q("[data-report=remove-picture]"));
		expect(send().disabled).toBe(false);
	});

	it("takes at most 4, and a removed picture stops its upload and is not sent", async () => {
		const signals: AbortSignal[] = [];
		let n = 0;
		const upload = vi.fn(async (_f: File, o: { signal: AbortSignal }) => (signals.push(o.signal), `lib-${++n}`));
		const props = await show({ pictures: { ...pictureWords, upload } });
		fill();
		pick("1", "2", "3", "4", "5");
		await settle();
		expect(upload).toHaveBeenCalledTimes(4);
		expect(q<HTMLButtonElement>("[data-report=add-pictures]")!.disabled).toBe(true);
		all("[data-report=remove-picture]")[1].click();
		await settle();
		expect(signals.map((s) => s.aborted)).toEqual([false, true, false, false]);
		expect(URL.revokeObjectURL).toHaveBeenCalledExactlyOnceWith("blob:p2");
		send().click();
		await settle();
		expect(props.form.onsend).toHaveBeenCalledWith(expect.objectContaining({ pictures: ["lib-1", "lib-3", "lib-4"] }));
	});

	it("stops the uploads when the page goes", async () => {
		let signal!: AbortSignal;
		await show({ pictures: { ...pictureWords, upload: (_f: File, o: { signal: AbortSignal }) => ((signal = o.signal), new Promise(() => {})) } });
		pick("a.png");
		unmount(app!);
		app = undefined;
		expect(signal.aborted).toBe(true);
	});
});
