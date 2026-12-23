// One tip with the product's icon (Product Kit amus). jsdom has no layout or colours: these check the
// theme names, and the PR records the contrast and sizes measured in a browser.
import { createRawSnippet, flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TipCard } from "../lib/components/tip-card/index.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const snippet = (html: string) => createRawSnippet(() => ({ render: () => html }));
const icon = snippet('<svg data-testid="bulb"></svg>');
const card = () => document.querySelector<HTMLElement>("[data-slot=tip-card]")!;
const body = () => document.querySelector<HTMLElement>("[data-slot=tip-card-text]")!;
const classes = (el: Element) => (el.getAttribute("class") ?? "").split(/\s+/);

function show(props: Record<string, unknown> = {}) {
	app = mount(TipCard as never, { target: document.body, props: { icon, text: "Tap a word.", ...props } } as never);
	flushSync();
}

describe("TipCard", () => {
	it("shows the product's icon, hidden from screen readers, and announces the text politely", () => {
		show();
		expect(card().getAttribute("role")).toBe("status");
		expect(document.querySelector("[data-testid=bulb]")!.closest("[aria-hidden=true]")).not.toBeNull();
		expect(body().textContent!.trim()).toBe("Tap a word.");
		expect(document.querySelector("button")).toBeNull();
	});

	it("renders children instead of text", () => {
		show({ children: snippet("<b>Bold</b>") });
		expect(body().querySelector("b")?.textContent).toBe("Bold");
		expect(body().textContent).not.toContain("Tap a word.");
	});

	it.each([
		[false, "text-card-foreground"],
		[true, "text-foreground"],
	])("compact %s: the text is the theme's own text colour, never the accent or a literal", (compact, colour) => {
		show({ compact, onrollup: vi.fn(), rollUpLabel: "Roll up" });
		expect(classes(card())).toContain(colour);
		expect(body().className).not.toMatch(/(^|\s)(dark:)?text-(warning|muted)/);
		expect(document.body.innerHTML).not.toMatch(/-(amber|yellow|red|green|blue)-\d|dark:text-/);
	});

	it("rolls up with the product's label, without a close button", () => {
		const onrollup = vi.fn();
		show({ onrollup, rollUpLabel: "Replier le conseil" });
		const buttons = [...document.querySelectorAll("button")];
		expect(buttons.map((b) => b.getAttribute("aria-label"))).toEqual(["Replier le conseil"]);
		buttons[0].click();
		expect(onrollup).toHaveBeenCalledOnce();
	});

	it("puts roll up and close side by side, each doing its own job", () => {
		const onrollup = vi.fn();
		const onclose = vi.fn();
		show({ onrollup, rollUpLabel: "Roll up", onclose });
		const [up, close] = [...document.querySelectorAll("button")];
		expect(close.getAttribute("aria-label")).toBe("Dismiss");
		close.click();
		expect(onclose).toHaveBeenCalledOnce();
		expect(onrollup).not.toHaveBeenCalled();
		up.click();
		expect(onrollup).toHaveBeenCalledOnce();
	});

	it("closes with the product's label", () => {
		show({ onclose: vi.fn(), closeLabel: "Fermer" });
		expect(document.querySelector("button")!.getAttribute("aria-label")).toBe("Fermer");
	});

	it("compact has no border or background and holds two lines; the card shows the whole text", () => {
		show({ compact: true });
		expect(classes(card())).not.toContain("border");
		expect(card().className).not.toMatch(/(^|\s)bg-/);
		expect(classes(body())).toContain("line-clamp-2");
		unmount(app!);
		show();
		expect(classes(card())).toContain("border");
		expect(classes(body())).not.toContain("line-clamp-2");
	});

	it("passes attributes, a class and a style on, for the product's fade", () => {
		show({ "aria-label": "Coach settings", "data-testid": "home-tip", style: "opacity: 0", class: "mb-6" });
		expect(card().getAttribute("aria-label")).toBe("Coach settings");
		expect(card().dataset.testid).toBe("home-tip");
		expect(card().style.opacity).toBe("0");
		expect(classes(card())).toContain("mb-6");
	});
});

describe("TipCard with a title", () => {
	const actions = createRawSnippet(() => ({ render: () => '<button data-testid="start">Practise 10 words</button>' }));
	const heading = () => document.querySelector<HTMLElement>("[data-slot=tip-card-title]")!;
	const titled = (props: Record<string, unknown> = {}) => show({ title: "Practise your saved words", ...props });

	it("is a region named by its heading, and not a live message", () => {
		titled();
		expect(card().getAttribute("role")).toBe("region");
		expect(heading().tagName).toBe("H2");
		expect(heading().textContent).toBe("Practise your saved words");
		expect(card().getAttribute("aria-labelledby")).toBe(heading().id);
		expect(heading().id).not.toBe("");
		expect(document.querySelector("[role=status], [role=alert], [aria-live]")).toBeNull();
		expect(card().hasAttribute("title")).toBe(false);
	});

	it("takes a lower heading level", () => {
		titled({ level: 3 });
		expect(heading().tagName).toBe("H3");
	});

	it("reads in the order it shows: title, close, text, actions", () => {
		titled({ onclose: vi.fn(), closeLabel: "Fermer", actions });
		const parts = [...card().querySelectorAll("[data-slot=tip-card-title], button, [data-slot=tip-card-text]")];
		expect(parts.map((el) => el.getAttribute("aria-label") ?? el.textContent!.trim())).toEqual([
			"Practise your saved words",
			"Fermer",
			"Tap a word.",
			"Practise 10 words",
		]);
		expect(document.querySelector("[data-testid=bulb]")!.closest("[aria-hidden=true]")).not.toBeNull();
	});

	it("closes only from the close button, with the kit's label by default", () => {
		const onclose = vi.fn();
		titled({ onclose, actions });
		document.querySelector<HTMLElement>("[data-testid=start]")!.click();
		expect(onclose).not.toHaveBeenCalled();
		document.querySelector<HTMLElement>("[aria-label=Dismiss]")!.click();
		expect(onclose).toHaveBeenCalledOnce();
	});

	it("draws no empty text or actions area", () => {
		titled({ text: undefined });
		expect(body()).toBeNull();
		expect(document.querySelector("[data-slot=tip-card-actions]")).toBeNull();
	});

	it("passes attributes and a class on", () => {
		titled({ "data-testid": "words-card", class: "mb-6" });
		expect(card().dataset.testid).toBe("words-card");
		expect(classes(card())).toContain("mb-6");
	});
});
