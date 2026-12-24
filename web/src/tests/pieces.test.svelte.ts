// Small page pieces, first batch (DD j0db): command, empty, copy-button, secret-once, notice, state.
import { createRawSnippet, flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import CommandFixture from "./CommandFixture.svelte";
import { CopyButton, copyText } from "../lib/components/copy-button/index.js";
import { Notice } from "../lib/components/notice/index.js";
import { SecretOnce } from "../lib/components/secret-once/index.js";
import { EmptyState, ErrorState, LoadingState } from "../lib/components/state/index.js";

// jsdom has no scrollIntoView; bits-ui Command calls it on the selected item.
if (!Element.prototype.scrollIntoView) Element.prototype.scrollIntoView = () => {};

const snippet = (html: string) => createRawSnippet(() => ({ render: () => html }));
const settle = async () => {
	for (let i = 0; i < 3; i++) await tick();
	await new Promise((r) => setTimeout(r, 0));
	flushSync();
};

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

describe("command", () => {
	it("renders the shadcn command parts from the kit", () => {
		app = mount(CommandFixture, { target: document.body });
		flushSync();
		expect(document.querySelector('[data-slot="command"]')).not.toBeNull();
		expect(document.querySelector('[data-slot="command-input"]')).not.toBeNull();
		expect([...document.querySelectorAll('[data-slot="command-item"]')].map((e) => e.textContent?.trim())).toEqual(["Defects", "Settings"]);
	});

	it("keeps 16 px input text on a phone so iOS does not zoom (aiyk)", () => {
		app = mount(CommandFixture, { target: document.body });
		flushSync();
		const classes = document.querySelector('[data-slot="command-input"]')!.className.split(/\s+/);
		expect(classes).toContain("text-base");
		expect(classes).toContain("md:text-sm");
		expect(classes).not.toContain("text-sm");
	});
});

describe("copyText", () => {
	it("is true when the write works and false when it throws", async () => {
		const write = vi.fn(async () => {});
		expect(await copyText("abc", write)).toBe(true);
		expect(write).toHaveBeenCalledWith("abc");
		expect(await copyText("abc", async () => Promise.reject(new Error("denied")))).toBe(false);
	});
});

describe("CopyButton", () => {
	it("copies and says Copied, in the product's words", async () => {
		const onResult = vi.fn();
		const write = vi.fn(async () => {});
		app = mount(CopyButton, { target: document.body, props: { value: "tok_1", label: "Copy token", copiedLabel: "Kopiert", write, onResult } });
		const button = document.querySelector("button")!;
		expect(button.textContent?.trim()).toBe("Copy token");
		button.click();
		await settle();
		expect(write).toHaveBeenCalledWith("tok_1");
		expect(onResult).toHaveBeenCalledWith(true);
		expect(button.textContent?.trim()).toBe("Kopiert");
		expect(document.querySelector('[role="status"]')).toBeNull();
	});

	it("says when the copy failed", async () => {
		app = mount(CopyButton, { target: document.body, props: { value: "x", label: "Copy", write: () => Promise.reject(new Error("no")) } });
		document.querySelector("button")!.click();
		await settle();
		expect(document.querySelector('[role="status"]')?.textContent).toBe("Copy failed. Select the text and copy it manually.");
	});

	it("as an icon button keeps the label as its name", () => {
		app = mount(CopyButton, { target: document.body, props: { value: "KEY=1", label: "Copy KEY", iconOnly: true } });
		flushSync();
		const button = document.querySelector("button")!;
		expect(button.getAttribute("aria-label")).toBe("Copy KEY");
		expect(button.textContent?.trim()).toBe("");
	});
});

describe("Notice", () => {
	// jsdom has no layout, so this checks the classes; the widths were measured in Chromium (DD pd2w).
	it("keeps its text column inside the box, so one long unbroken word wraps", () => {
		app = mount(Notice, { target: document.body, props: { text: "GOOGLE_OAUTH_CLIENT_SECRET_ENCRYPTION_KEY" } });
		const box = [...document.querySelector("[data-slot=notice]")!.classList];
		expect(box).toEqual(expect.arrayContaining(["grid-cols-1", "has-[>svg]:grid-cols-[auto_minmax(0,1fr)]", "break-words"]));
	});

	it.each([
		["info", "status"],
		["warning", "status"],
		["success", "status"],
		["error", "alert"],
	] as const)("%s is role=%s with an icon and theme tokens", (tone, role) => {
		app = mount(Notice, { target: document.body, props: { tone, text: "Saved." } });
		const el = document.querySelector('[data-slot="notice"]')!;
		expect(el.getAttribute("role")).toBe(role);
		expect(el.getAttribute("data-tone")).toBe(tone);
		expect(el.querySelector("svg")).not.toBeNull();
		expect(el.textContent).toContain("Saved.");
		expect(el.className).toContain(tone === "error" ? "text-destructive" : `text-${tone}`);
		expect(el.className).not.toMatch(/-(red|green|amber|blue)-\d/);
	});

	it("closes with the product's label", () => {
		const onclose = vi.fn();
		app = mount(Notice, { target: document.body, props: { text: "x", onclose, closeLabel: "Fermer" } });
		const close = document.querySelector<HTMLButtonElement>('button[aria-label="Fermer"]')!;
		close.click();
		expect(onclose).toHaveBeenCalledOnce();
	});

	it("renders children instead of text", () => {
		app = mount(Notice, { target: document.body, props: { children: snippet("<b>Bold</b>") } });
		expect(document.querySelector('[data-slot="notice"] b')?.textContent).toBe("Bold");
	});
});

describe("SecretOnce", () => {
	it("shows the value once with a copy button, a warning and Done", () => {
		const ondismiss = vi.fn();
		app = mount(SecretOnce, {
			target: document.body,
			props: { id: "tok", label: "New token", value: "dd_ing_123", note: "Copy it now.", doneLabel: "Fertig", copyLabel: "Kopieren", ondismiss },
		});
		const input = document.querySelector<HTMLInputElement>("#tok")!;
		expect(input.value).toBe("dd_ing_123");
		expect(input.readOnly).toBe(true);
		expect(document.querySelector('label[for="tok"]')?.textContent).toBe("New token");
		expect(document.querySelector('[data-slot="notice"]')?.getAttribute("data-tone")).toBe("warning");
		const buttons = [...document.querySelectorAll("button")].map((b) => b.textContent?.trim());
		expect(buttons).toEqual(["Kopieren", "Fertig"]);
		document.querySelectorAll("button")[1].click();
		expect(ondismiss).toHaveBeenCalledOnce();
	});

	it("draws Done as an outline button, or the primary one with donePrimary", () => {
		const props = { id: "tok", label: "New token", value: "v", note: "n", ondismiss: () => {} };
		app = mount(SecretOnce, { target: document.body, props });
		let done = document.querySelectorAll("button")[1];
		expect(done.className).toContain("border-border");
		expect(done.className).not.toContain("bg-primary");
		unmount(app);
		app = mount(SecretOnce, { target: document.body, props: { ...props, donePrimary: true } });
		done = document.querySelectorAll("button")[1];
		expect(done.className).toContain("bg-primary");
	});

	it("reports each copy with oncopy", async () => {
		const writeText = vi.fn().mockResolvedValueOnce(undefined).mockRejectedValueOnce(new Error("denied"));
		vi.stubGlobal("navigator", { clipboard: { writeText } });
		try {
			const oncopy = vi.fn();
			app = mount(SecretOnce, {
				target: document.body,
				props: { id: "tok", label: "New token", value: "dd_ing_123", note: "n", oncopy, ondismiss: () => {} },
			});
			const copy = document.querySelectorAll("button")[0];
			copy.click();
			await settle();
			copy.click();
			await settle();
			expect(writeText).toHaveBeenCalledWith("dd_ing_123");
			expect(oncopy.mock.calls).toEqual([[true], [false]]);
		} finally {
			vi.unstubAllGlobals();
		}
	});
});

describe("states", () => {
	it("LoadingState announces its label", () => {
		app = mount(LoadingState, { target: document.body, props: { label: "Chargement…" } });
		const el = document.querySelector('[data-slot="loading-state"]')!;
		expect(el.getAttribute("role")).toBe("status");
		expect(el.textContent?.trim()).toBe("Chargement…");
	});

	it("ErrorState has no retry unless asked, and disables it while retrying", async () => {
		app = mount(ErrorState, { target: document.body, props: { message: "Could not load.", title: "Error" } });
		expect(document.querySelector("button")).toBeNull();
		expect(document.querySelector('[data-slot="error-state"]')?.textContent).toContain("Could not load.");
		unmount(app);
		let finish = () => {};
		const onretry = vi.fn(() => new Promise<void>((r) => (finish = r)));
		app = mount(ErrorState, { target: document.body, props: { message: "x", onretry, retryLabel: "Retry" } });
		const button = document.querySelector("button")!;
		expect(button.textContent?.trim()).toBe("Retry");
		button.click();
		flushSync();
		expect(onretry).toHaveBeenCalledOnce();
		expect(button.disabled).toBe(true);
		finish();
		await settle();
		expect(button.disabled).toBe(false);
	});

	it("ErrorState is red by default, calm with variant default, and keeps details behind a closed disclosure", () => {
		app = mount(ErrorState, { target: document.body, props: { message: "Could not load." } });
		let el = document.querySelector('[data-slot="error-state"]')!;
		expect(el.className).toContain("text-destructive");
		expect(el.querySelector("details")).toBeNull();
		unmount(app);
		app = mount(ErrorState, {
			target: document.body,
			props: { message: "This is usually temporary.", variant: "default", details: "fetch failed: 502", detailsLabel: "Détails" },
		});
		el = document.querySelector('[data-slot="error-state"]')!;
		expect(el.className).not.toContain("text-destructive");
		const details = el.querySelector("details")!;
		expect(details.open).toBe(false);
		expect(details.querySelector("summary")?.textContent).toBe("Détails");
		expect(details.querySelector("p")?.textContent).toBe("fetch failed: 502");
		unmount(app);
		app = mount(ErrorState, { target: document.body, props: { message: "x", details: null } });
		expect(document.querySelector("details")).toBeNull();
	});

	it("ErrorState puts the message, Try again and the details on rows of their own (DD dwtm)", () => {
		app = mount(ErrorState, {
			target: document.body,
			props: { message: "Nothing has been lost.", variant: "default", details: "job-postings 502", onretry: () => {} },
		});
		const description = document.querySelector('[data-slot="alert-description"]')!;
		// No bare text beside the button: the message is its own block, so the button can't share its line.
		const textNodes = [...description.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE && n.textContent?.trim());
		expect(textNodes).toEqual([]);
		const message = description.querySelector('[data-slot="error-state-message"]')!;
		expect(message.tagName).toBe("DIV");
		expect(message.textContent).toBe("Nothing has been lost.");
		const row = description.querySelector("button")!.parentElement!;
		expect(row.tagName).toBe("DIV");
		expect(row.parentElement).toBe(description);
		const order = [...description.children].map((c) => c.tagName);
		expect(order).toEqual(["DIV", "DIV", "DETAILS"]);
	});

	it("EmptyState shows title, description, icon and action", () => {
		app = mount(EmptyState, {
			target: document.body,
			props: { title: "No hosts yet", description: "Add one to start.", icon: snippet("<svg data-x></svg>"), action: snippet("<a href='/new'>Add</a>") },
		});
		const el = document.querySelector('[data-slot="empty-state"]')!;
		expect(el.textContent).toContain("No hosts yet");
		expect(el.textContent).toContain("Add one to start.");
		expect(el.querySelector("svg[data-x]")).not.toBeNull();
		expect(el.querySelector("a")?.getAttribute("href")).toBe("/new");
		expect(el.className).toContain("border-dashed");
	});
});
