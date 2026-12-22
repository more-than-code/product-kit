// SettingsGroup and SettingsRow (DD hjde).
import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import SettingsFixture from "./SettingsFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});
const show = (props: { onlink?: (e: MouseEvent) => void; error?: string } = {}) => {
	app = mount(SettingsFixture, { target: document.body, props });
	flushSync();
};
const q = <T extends Element = HTMLElement>(selector: string) => document.querySelector<T>(selector)!;
const textOf = (ids: string | null) => ids?.split(" ").map((id) => document.getElementById(id)?.textContent);

describe("SettingsGroup", () => {
	it("is a section named by its heading, with its kind and anchor", () => {
		show();
		const section = q("section#account");
		expect(section.dataset.kind).toBe("account");
		expect(textOf(section.getAttribute("aria-labelledby"))).toEqual(["Account"]);
		expect(section.querySelector("h2")?.textContent).toBe("Account");
		expect(section.textContent).toContain("Signed in");
	});
});

describe("SettingsRow", () => {
	it("is one link with href: text, trailing and a chevron inside it", () => {
		const onlink = vi.fn((e: MouseEvent) => e.preventDefault());
		show({ onlink });
		const link = q<HTMLAnchorElement>("[data-testid=link]");
		expect(link.tagName).toBe("A");
		expect(link.getAttribute("href")).toBe("/settings/devices");
		expect(link.textContent).toContain("3 devices");
		expect(link.querySelector("[data-dot]")).not.toBeNull();
		expect(link.querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
		expect(link.className).toContain("min-h-11");
		link.click();
		expect(onlink).toHaveBeenCalledOnce();
	});

	it("is a line of information without href or control", () => {
		show();
		const info = q("[data-testid=info]");
		expect(info.tagName).toBe("DIV");
		expect(info.querySelector("svg, label, a, button")).toBeNull();
		expect(info.querySelector("[data-avatar]")).not.toBeNull();
	});

	it("names a control by its title, and a press on the text works it", () => {
		show();
		const control = q("[role=switch]");
		expect(textOf(control.getAttribute("aria-labelledby"))).toEqual(["Voice"]);
		expect(textOf(control.getAttribute("aria-describedby"))).toEqual(["Read replies aloud"]);
		q<HTMLLabelElement>(`label[for="${control.id}"]`).click();
		flushSync();
		expect(control.getAttribute("aria-checked")).toBe("true");
		const select = q("select");
		expect(textOf(select.getAttribute("aria-labelledby"))).toEqual(["Language"]);
		expect(select.hasAttribute("aria-describedby")).toBe(false);
	});

	it("says in the row that a change was not saved", () => {
		show({ error: "Not saved. Try again." });
		expect(q("[role=alert]").textContent).toBe("Not saved. Try again.");
		expect(textOf(q("[role=switch]").getAttribute("aria-describedby"))).toEqual(["Read replies aloud", "Not saved. Try again."]);
	});
});
