import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import NativeSelectFixture from "./NativeSelectFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const classes = (el: Element | null) => (el?.getAttribute("class") ?? "").split(/\s+/);

describe("NativeSelect", () => {
	it("renders a real select with its options and groups, and the bound value selected", () => {
		app = mount(NativeSelectFixture, { target: document.body, props: {} });
		flushSync();
		const select = document.querySelector("select")!;
		expect(select.dataset.slot).toBe("native-select");
		expect(select.name).toBe("pick");
		expect(select.required).toBe(true);
		expect(select.labels?.[0]?.textContent).toBe("Pick");
		expect([...select.options].map((o) => o.textContent)).toEqual(["Alpha", "Beta", "Gamma"]);
		expect(select.querySelector("optgroup")?.label).toBe("More");
		expect(select.value).toBe("b");
	});

	it("binds the chosen value as a string", () => {
		const props = $state({ value: "a" });
		app = mount(NativeSelectFixture, { target: document.body, props });
		flushSync();
		const select = document.querySelector("select")!;
		expect(select.value).toBe("a");
		select.value = "c";
		select.dispatchEvent(new Event("change", { bubbles: true }));
		flushSync();
		expect(props.value).toBe("c");
		expect(document.querySelector("[data-testid=value]")?.textContent).toBe("c");
	});

	it("puts the caller's class on the wrapper and keeps the chevron out of the accessibility tree", () => {
		app = mount(NativeSelectFixture, { target: document.body, props: {} });
		const wrapper = document.querySelector("[data-slot=native-select-wrapper]");
		expect(classes(wrapper)).toContain("w-full");
		const icon = document.querySelector("[data-slot=native-select-icon]");
		expect(icon?.getAttribute("aria-hidden")).toBe("true");
		expect(classes(icon)).toContain("pointer-events-none");
	});

	it("is 44 px tall with 16 px text below 640 px, in both sizes", () => {
		for (const size of ["default", "sm"] as const) {
			app = mount(NativeSelectFixture, { target: document.body, props: { size } });
			const c = classes(document.querySelector("select"));
			expect(c, size).toContain("max-sm:h-11");
			expect(c, size).toContain("max-sm:data-[size=sm]:h-11");
			expect(c, size).toContain("text-base");
			expect(c, size).toContain("md:text-sm");
			unmount(app);
			app = undefined;
			document.body.innerHTML = "";
		}
	});

	it("puts selectClass on the select, in place of the kit's height and background", () => {
		app = mount(NativeSelectFixture, { target: document.body, props: { selectClass: "h-10 bg-card dark:bg-card" } });
		const c = classes(document.querySelector("select"));
		expect(c).toEqual(expect.arrayContaining(["h-10", "bg-card", "dark:bg-card"]));
		for (const gone of ["h-8", "bg-transparent", "dark:bg-input/30"]) expect(c, gone).not.toContain(gone);
		expect(classes(document.querySelector("[data-slot=native-select-wrapper]"))).not.toContain("h-10");
	});

	it("keeps the arrow's room and the phone size when selectClass is an input's class", () => {
		app = mount(NativeSelectFixture, { target: document.body, props: { selectClass: "h-10 px-3 text-sm" } });
		const c = classes(document.querySelector("select"));
		expect(c).toEqual(expect.arrayContaining(["px-3", "pr-8", "text-sm", "max-sm:h-11", "max-sm:text-base"]));
	});

	it("disables the select and dims the wrapper", () => {
		app = mount(NativeSelectFixture, { target: document.body, props: { disabled: true } });
		expect(document.querySelector("select")?.disabled).toBe(true);
		expect(classes(document.querySelector("[data-slot=native-select-wrapper]"))).toContain("has-[select:disabled]:opacity-50");
	});

	it("uses token colours only", () => {
		app = mount(NativeSelectFixture, { target: document.body, props: {} });
		const html = document.body.innerHTML;
		expect(html).not.toMatch(/#[0-9a-f]{3,8}\b|rgb\(|oklch\(|-(red|blue|gray|slate|zinc)-\d{2,3}/i);
	});
});
