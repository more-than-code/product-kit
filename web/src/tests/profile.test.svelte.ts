// A person's own profile: the card, placing a picture, and what is sent.
import { flushSync, mount, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Avatar, avatarInitial, avatarSrc } from "../lib/components/account-menu/index.js";
import { setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import { en } from "../lib/components/i18n/kit-en.js";
import { cropSide, fitCrop, moveCrop, startCrop } from "../lib/components/profile/crop.js";
import { ProfileCard } from "../lib/components/profile/index.js";
import { cutPicture, openPicture } from "../lib/components/profile/picture-file.js";
import { AccountRefusal } from "../lib/components/sign-in/index.js";

/** What the page drew, and the pictures it opened: jsdom has neither a canvas nor createImageBitmap. */
const drawn: { size: [number, number]; args: number[] }[] = [];
let bitmap = { width: 400, height: 300, close: vi.fn() };
const opens = vi.fn(async (_file: Blob, _options?: ImageBitmapOptions) => bitmap);

beforeEach(() => {
	drawn.length = 0;
	bitmap = { width: 400, height: 300, close: vi.fn() };
	opens.mockClear();
	vi.stubGlobal("createImageBitmap", opens);
	vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(function (this: HTMLCanvasElement) {
		const canvas = this;
		return {
			fillRect: vi.fn(),
			drawImage: (_from: unknown, ...args: number[]) => drawn.push({ size: [canvas.width, canvas.height], args }),
		} as never;
	});
	vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation(function (this: HTMLCanvasElement, done, type) {
		done(new Blob([`${this.width}x${this.height}`], { type }));
	});
});

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	setKitTable(en);
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

const settle = async () => {
	for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0));
	flushSync();
};

/** Shows the card; the returned props are live, as a page's are. */
async function show(props: Record<string, unknown> = {}) {
	const live = $state({
		name: "Ada",
		picture: null as string | null,
		email: "ada@example.com",
		methodsHref: "/settings/sign-in",
		onsavename: vi.fn(async (_name: string) => {}),
		onsavepicture: vi.fn(async (_picture: Blob) => {}),
		onremovepicture: vi.fn(async () => {}),
		...props,
	});
	app = mount(ProfileCard, { target: document.body, props: live });
	await settle();
	return live;
}
const find = <T extends HTMLElement = HTMLElement>(selector: string) => document.querySelector<T>(selector);
const field = () => find<HTMLInputElement>("input[name=name]")!;
const save = () => find<HTMLButtonElement>("form button[type=submit]")!;
const note = () => find(`#${CSS.escape(field().getAttribute("aria-describedby")!)}`)!.textContent!.trim();
const dialog = () => find("[role=dialog]");
const question = () => find("[role=alertdialog]");
const named = (name: string, inside: ParentNode = document) => [...inside.querySelectorAll<HTMLElement>("button")].find((b) => b.textContent?.trim() === name)!;
const news = () => [...document.querySelectorAll("[role=status].sr-only")].map((e) => e.textContent).join("");
const type = (value: string) => {
	field().value = value;
	field().dispatchEvent(new Event("input", { bubbles: true }));
	flushSync();
};
const submit = async () => {
	find("form")!.dispatchEvent(new SubmitEvent("submit", { bubbles: true, cancelable: true }));
	await settle();
};
async function pick(file = new File(["x"], "photo.jpg", { type: "image/jpeg" })) {
	const input = find<HTMLInputElement>("input[type=file]")!;
	Object.defineProperty(input, "files", { configurable: true, value: [file] });
	input.dispatchEvent(new Event("change", { bubbles: true }));
	await settle();
}

describe("Avatar", () => {
	it("shows an https address or a path on the own origin, and nothing that leaves it", () => {
		for (const url of ["https://a.example/x.png", "/api/users/7/picture?v=2"]) expect(avatarSrc(url)).toBe(url);
		for (const url of ["//evil.example/x.png", "/\\evil.example/x.png", "/\t/evil.example/x.png", "\\\\evil.example", "http://a.example/x.png", "data:image/png,x", "javascript:alert(1)", "blob:https://a.example/1", "picture.png", " ", "", null, undefined])
			expect(avatarSrc(url), String(url)).toBeNull();
	});

	it("starts a name that begins with an emoji with the whole emoji", () => {
		expect(avatarInitial("🦊 Fox")).toBe("🦊");
		expect(avatarInitial(" 张三")).toBe("张");
		expect(avatarInitial("  ")).toBe("?");
	});

	it("tries a new address after an earlier one failed", () => {
		const props = $state({ name: "Ada", src: "/a?v=1", class: "size-16" });
		app = mount(Avatar, { target: document.body, props });
		flushSync();
		expect(find("img")!.className).toContain("size-16");
		find("img")!.dispatchEvent(new Event("error"));
		flushSync();
		expect(find("[data-slot=avatar]")!.textContent).toBe("A");
		props.src = "/a?v=2";
		flushSync();
		expect(find("img")!.getAttribute("src")).toBe("/a?v=2");
	});
});

describe("placing a picture", () => {
	const wide = { width: 400, height: 300 };

	it("starts with the largest square, in the middle", () => {
		expect(startCrop(wide)).toEqual({ x: 200, y: 150, zoom: 1 });
		expect(cropSide(wide, startCrop(wide))).toBe(300);
	});

	it("never shows past an edge, or zooms out of 1 to 4", () => {
		expect(moveCrop(wide, startCrop(wide), 1, 1)).toEqual({ x: 150, y: 150, zoom: 1 });
		expect(moveCrop(wide, startCrop(wide), -1, -1)).toEqual({ x: 250, y: 150, zoom: 1 });
		expect(fitCrop(wide, { x: 0, y: 0, zoom: 9 })).toEqual({ x: 37.5, y: 37.5, zoom: 4 });
		expect(fitCrop(wide, { x: 0, y: 0, zoom: 0.1 })).toEqual({ x: 150, y: 150, zoom: 1 });
	});

	it("moves by the square's side, so the picture stays under the finger at every zoom", () => {
		expect(moveCrop(wide, { x: 200, y: 150, zoom: 2 }, 0.1, -0.1)).toEqual({ x: 185, y: 165, zoom: 2 });
	});

	it("opens a large photo at a working size, the right way up, and lets it go", async () => {
		bitmap = { width: 6000, height: 4000, close: vi.fn() };
		const canvas = await openPicture(new Blob(["x"]));
		expect([canvas.width, canvas.height]).toEqual([1536, 1024]);
		expect(opens.mock.calls[0]![1]).toEqual({ imageOrientation: "from-image" });
		expect(bitmap.close).toHaveBeenCalledOnce();
		bitmap = { width: 20000, height: 1000, close: vi.fn() };
		const strip = await openPicture(new Blob(["x"]));
		expect([strip.width, strip.height]).toEqual([4096, 205]);
	});

	it("sends a JPEG of 256 by 256", async () => {
		const canvas = await openPicture(new Blob(["x"]));
		const blob = await cutPicture(canvas, startCrop(canvas));
		expect(blob.type).toBe("image/jpeg");
		expect(await blob.text()).toBe("256x256");
		expect(drawn.at(-1)).toEqual({ size: [256, 256], args: [50, 0, 300, 300, 0, 0, 256, 256] });
	});
});

describe("ProfileCard", () => {
	it("shows the picture, the name and the address, with the way to change it", async () => {
		await show({ picture: "/me/picture?v=1" });
		expect(find("img")!.getAttribute("src")).toBe("/me/picture?v=1");
		expect(field().value).toBe("Ada");
		expect(document.body.textContent).toContain("ada@example.com");
		expect(find("a")!.getAttribute("href")).toBe("/settings/sign-in");
		expect(note()).toBe("Other people see this name.");
	});

	it("saves a trimmed name once, and says so", async () => {
		let done = () => {};
		const live = await show({ onsavename: vi.fn(() => new Promise<void>((r) => (done = r))) });
		expect(save().getAttribute("aria-disabled")).toBe("true");
		await submit();
		expect(live.onsavename).not.toHaveBeenCalled();
		type(" Ada Lovelace ");
		expect(save().getAttribute("aria-disabled")).toBeNull();
		await submit();
		await submit();
		expect(live.onsavename).toHaveBeenCalledExactlyOnceWith("Ada Lovelace");
		expect(save().getAttribute("aria-busy")).toBe("true");
		live.name = "Ada Lovelace";
		done();
		await settle();
		expect(field().value).toBe("Ada Lovelace");
		expect(note()).toBe("Name saved.");
		expect(save().getAttribute("aria-disabled")).toBe("true");
		type("Ada L");
		expect(note()).toBe("Other people see this name.");
	});

	it("keeps what was typed when a name is refused, and puts the focus on the field", async () => {
		const live = await show({ onsavename: vi.fn(async () => Promise.reject(new AccountRefusal("invalid_name", 400))) });
		type("   ");
		await submit();
		expect(live.onsavename).not.toHaveBeenCalled();
		expect(note()).toBe("Enter a name of 1 to 100 characters, on one line and without hidden characters.");
		expect(field().getAttribute("aria-invalid")).toBe("true");
		expect(document.activeElement).toBe(field());
		type("Ada B");
		await submit();
		expect(note()).toBe("Enter a name of 1 to 100 characters, on one line and without hidden characters.");
		expect(field().value).toBe("Ada B");
	});

	it("says it in general words when something else went wrong", async () => {
		await show({ onsavename: vi.fn(async () => Promise.reject(new Error("pq: secret"))) });
		type("Ada B");
		await submit();
		expect(note()).not.toBe("");
		expect(note()).not.toContain("pq");
		expect(field().getAttribute("aria-invalid")).toBe("true");
	});

	it("places a picked picture, sends the square and closes", async () => {
		const live = await show();
		await pick();
		expect(dialog()!.textContent).toContain("Place your picture");
		await named("Save picture", dialog()!).click();
		await settle();
		const sent = live.onsavepicture.mock.calls[0]![0];
		expect(sent.type).toBe("image/jpeg");
		expect(dialog()).toBeNull();
		expect(news()).toBe("Picture saved.");
		expect(document.activeElement?.textContent?.trim()).toBe("Change picture");
	});

	it("moves with the arrow keys, a finger, and two fingers to zoom", async () => {
		await show();
		await pick();
		const place = find("[data-profile=place]")!;
		Object.defineProperty(place, "clientWidth", { value: 300 });
		const shown = () => drawn.at(-1)!.args.slice(0, 3);
		expect(shown()).toEqual([50, 0, 300]);
		const key = new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true, cancelable: true });
		place.dispatchEvent(key);
		flushSync();
		expect(key.defaultPrevented).toBe(true);
		expect(shown()).toEqual([35, 0, 300]);
		const point = (type: string, pointerId: number, clientX: number, clientY = 0) => {
			place.dispatchEvent(new PointerEvent(type, { pointerId, clientX, clientY, bubbles: true, pointerType: "touch" }));
			flushSync();
		};
		point("pointerdown", 1, 100);
		point("pointermove", 1, 115);
		expect(shown()).toEqual([20, 0, 300]);
		point("pointerdown", 2, 215);
		point("pointermove", 2, 315);
		expect(shown()[2]).toBe(150);
		expect(find<HTMLInputElement>("input[type=range]")!.value).toBe("2");
		point("pointerup", 1, 115);
		point("pointerup", 2, 315);
		const before = shown();
		point("pointermove", 2, 0);
		expect(shown()).toEqual(before);
	});

	it("keeps the picture placed when it is refused, and does not close while it is sent", async () => {
		let refuse = (_: unknown) => {};
		await show({ onsavepicture: vi.fn(() => new Promise((_, no) => (refuse = no))) });
		await pick();
		named("Save picture", dialog()!).click();
		await settle();
		document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
		await settle();
		expect(dialog()).not.toBeNull();
		refuse(new AccountRefusal("picture_too_large", 413));
		await settle();
		expect(dialog()!.querySelector("[role=alert]")!.textContent).toContain("This picture was not accepted. Choose another one.");
	});

	it("starts the next picture without the last one's refusal", async () => {
		await show({ onsavepicture: vi.fn(async () => Promise.reject(new AccountRefusal("invalid_picture", 400))) });
		await pick();
		named("Save picture", dialog()!).click();
		await settle();
		expect(dialog()!.querySelector("[role=alert]")).not.toBeNull();
		named("Cancel", dialog()!).click();
		await settle();
		bitmap = { width: 300, height: 400, close: vi.fn() };
		await pick();
		expect(dialog()).not.toBeNull();
		expect(dialog()!.querySelector("[role=alert]")).toBeNull();
	});

	it("forgets a finger that was down when the dialog closed", async () => {
		await show();
		await pick();
		const point = (type: string, pointerId: number, clientX: number) => {
			find("[data-profile=place]")!.dispatchEvent(new PointerEvent(type, { pointerId, clientX, bubbles: true, pointerType: "touch" }));
			flushSync();
		};
		point("pointerdown", 1, 100);
		named("Cancel", dialog()!).click();
		await settle();
		await pick();
		point("pointerdown", 2, 200);
		point("pointermove", 2, 300);
		expect(find<HTMLInputElement>("input[type=range]")!.value).toBe("1");
	});

	it("keeps what is typed while a name is being saved", async () => {
		let done = () => {};
		const live = await show({ onsavename: vi.fn(() => new Promise<void>((r) => (done = r))) });
		type("Ada B");
		await submit();
		type("Ada Bc");
		live.name = "Ada B";
		done();
		await settle();
		expect(field().value).toBe("Ada Bc");
		expect(note()).toBe("Other people see this name.");
		expect(save().getAttribute("aria-disabled")).toBeNull();
	});

	it("says when a file is not a picture, and takes the next one", async () => {
		await show();
		opens.mockRejectedValueOnce(new DOMException("no", "InvalidStateError"));
		await pick();
		expect(dialog()).toBeNull();
		expect(find("[role=alert]")!.textContent).toContain("This file could not be opened.");
		await pick();
		expect(dialog()).not.toBeNull();
		expect(find("[role=alert]")).toBeNull();
	});

	it("asks before it removes the picture, and shows Remove only with one", async () => {
		const live = await show();
		expect(find("[data-profile=remove-picture]")).toBeNull();
		live.picture = "/me/picture?v=1";
		await settle();
		live.onremovepicture = vi.fn(async () => {
			live.picture = null;
		});
		named("Remove").click();
		await settle();
		expect(live.onremovepicture).not.toHaveBeenCalled();
		named("Yes, remove", question()!).click();
		await settle();
		expect(live.onremovepicture).toHaveBeenCalledOnce();
		expect(question()).toBeNull();
		expect(news()).toBe("Picture removed.");
		expect(document.activeElement?.textContent?.trim()).toBe("Change picture");
	});

	it("leaves the question open with the reason when the removal fails", async () => {
		await show({ picture: "/me/picture?v=1", onremovepicture: vi.fn(async () => Promise.reject(new Error("no"))) });
		named("Remove").click();
		await settle();
		named("Yes, remove", question()!).click();
		await settle();
		expect(question()!.querySelector("[role=alert]")).not.toBeNull();
		expect(find("img")).not.toBeNull();
	});

	it("leaves the address out where the product has none to show", async () => {
		await show({ email: undefined });
		expect(find("a")).toBeNull();
	});
});
