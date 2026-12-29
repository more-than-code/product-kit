// The host card, and the meter it draws its usage with.
import { flushSync, mount, unmount, type ComponentProps } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { HostCard } from "../lib/components/host-card/index.js";
import { Meter } from "../lib/components/meter/index.js";
import HostCardFixture from "./HostCardFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const slot = (name: string, root: ParentNode = document) => root.querySelector<HTMLElement>(`[data-slot=${name}]`);
const slots = (name: string) => [...document.querySelectorAll<HTMLElement>(`[data-slot=${name}]`)];

describe("Meter", () => {
	function show(props: ComponentProps<typeof Meter>) {
		app = mount(Meter, { target: document.body, props });
		return { track: slot("meter-track")!, width: slot("meter-bar")?.style.width, text: slot("meter-text")!.textContent };
	}

	it("draws the share and says it in words, with the bar hidden from screen readers", () => {
		const { track, width, text } = show({ value: 19, text: "19% in use" });
		expect([width, text, track.getAttribute("aria-hidden")]).toEqual(["19%", "19% in use", "true"]);
	});

	it("measures against max and stays inside its track", () => {
		expect(show({ value: 3, max: 4, text: "3 of 4" }).width).toBe("75%");
		unmount(app!);
		expect(show({ value: 9, max: 4, text: "9 of 4" }).width).toBe("100%");
	});

	it.each([[0, 100], [-5, 100], [5, 0]])("fills nothing for %d of %d", (value, max) => {
		const { track, width } = show({ value, max, text: "0%" });
		expect(width).toBeUndefined();
		expect(track.className).not.toContain("border-dashed");
	});

	it.each([null, undefined, Number.NaN])("tells %s from a zero", (value) => {
		const { track, width } = show({ value, text: "No recent reading" });
		expect(width).toBeUndefined();
		expect(track.className).toContain("border-dashed");
	});
});

describe("HostCard", () => {
	const base: ComponentProps<typeof HostCard> = {
		title: "Specs",
		provider: "Example Cloud",
		location: ["Sydney", "Australia"],
		noProvider: "Not at a known cloud provider",
		missing: "Not reported",
		sizes: [
			{ label: "CPU", value: "2 CPUs" },
			{ label: "RAM", value: "3.8 GB" },
			{ label: "Disk", value: "34 GB" },
		],
	};
	function show(more: Partial<ComponentProps<typeof HostCard>> = {}) {
		const props = $state({ ...base, ...more });
		app = mount(HostCard, { target: document.body, props });
		return props;
	}
	const who = () => [slot("host-card-who")!.dataset.kind, slot("host-card-name")!.textContent, slot("host-card-place")!.textContent];

	it("is a region named by its heading", () => {
		show({ class: "mb-4" });
		const heading = document.querySelector("[role=heading]")!;
		expect(heading.textContent).toBe("Specs");
		expect(slot("card")!.getAttribute("role")).toBe("region");
		expect(slot("card")!.getAttribute("aria-labelledby")).toBe(heading.id);
		expect(slot("card")!.className).toContain("mb-4");
	});

	it.each([[undefined, "2"], [3, "3"]] as const)("with level %s has a heading of level %s", (level, shown) => {
		show({ level });
		expect(document.querySelector("[role=heading]")!.getAttribute("aria-level")).toBe(shown);
	});

	it("leads with the provider and the place", () => {
		show({ name: "vm-1", region: "ap-southeast-2" });
		expect(who()).toEqual(["cloud", "Example Cloud", "Sydney, Australia (ap-southeast-2)"]);
		expect(document.querySelector("svg")!.getAttribute("aria-hidden")).toBe("true");
	});

	it.each([
		["a place whose city and country are one word", ["Singapore", "Singapore"], undefined, "Singapore"],
		["the same with its region", ["Singapore", " singapore "], "ap-southeast-1", "Singapore (ap-southeast-1)"],
		["a place with no country", ["Sydney", null], undefined, "Sydney"],
		["one text", "Sydney, Australia", undefined, "Sydney, Australia"],
		["a region with no known place", [null, ""], "moon-1", "moon-1"],
		["nothing known", undefined, undefined, "Not reported"],
	])("shows %s", (_, location, region, text) => {
		show({ location, region });
		expect(who()[2]).toBe(text);
	});

	it.each([undefined, null, "", "  "])("leads with the machine's name when the provider is %j", (provider) => {
		show({ provider, name: "Raspberry Pi 4", location: undefined });
		expect(who()).toEqual(["server", "Raspberry Pi 4", "Not at a known cloud provider"]);
	});

	it("puts the product's words where a value is missing, never an empty space", () => {
		show({
			provider: null,
			sizes: [{ label: "CPU" }, { label: "RAM", value: null }, { label: "Disk", value: " " }],
			facts: [{ label: "System", value: "" }],
		});
		expect(who()[1]).toBe("Not reported");
		expect(slots("host-card-value").map((e) => e.textContent)).toEqual(Array(4).fill("Not reported"));
	});

	it("shows a bar only for a size with usage", () => {
		show({ sizes: [{ label: "CPU", value: "2 CPUs", usage: { percent: 1, text: "1% in use" } }, { label: "RAM", value: "3.8 GB" }] });
		expect(slots("meter-text").map((e) => e.textContent)).toEqual(["1% in use"]);
	});

	it("updates a figure in place and announces nothing", () => {
		const props = show({ sizes: [{ label: "CPU", value: "2 CPUs", usage: { percent: null, text: "No reading yet" } }] });
		const text = slot("meter-text");
		props.sizes = [{ label: "CPU", value: "2 CPUs", usage: { percent: 40, text: "40% in use" } }];
		flushSync();
		expect(slot("meter-text")).toBe(text);
		expect(text!.textContent).toBe("40% in use");
		expect(slot("meter-bar")!.style.width).toBe("40%");
		expect(document.querySelector("[aria-live], [role=status], [role=alert], [role=log], output")).toBeNull();
	});

	it("lists the facts in order, and draws no line without them", () => {
		show();
		expect(slot("host-card-facts")).toBeNull();
		unmount(app!);
		show({ facts: [{ label: "Machine", value: "m1" }, { label: "System", value: "Linux" }] });
		expect([...slot("host-card-facts")!.children].map((e) => e.textContent!.replace(/\s+/g, " ").trim())).toEqual(["Machine m1", "System Linux"]);
	});

	it("takes a status badge and a note", () => {
		show();
		expect(slot("card-action") ?? slot("host-card-note")).toBeNull();
		unmount(app!);
		app = mount(HostCardFixture, { target: document.body, props: base });
		expect(slot("card-action")!.textContent).toBe("online");
		expect(slot("host-card-note")!.textContent).toContain("Update the agent");
	});
});
