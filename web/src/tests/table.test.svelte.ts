import { flushSync, mount, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import TableFixture from "./TableFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

function cells() {
	return [...document.querySelectorAll("tbody td")] as HTMLTableCellElement[];
}

describe("Table stackLabels", () => {
	it("adds no labels by default", () => {
		app = mount(TableFixture, { target: document.body });
		expect(cells().some((c) => c.hasAttribute("data-label"))).toBe(false);
	});

	it("labels every cell but the first, skipping sr-only headings and colspan cells", () => {
		app = mount(TableFixture, { target: document.body, props: { stackLabels: true } });
		flushSync();
		const [name, status, actions, note] = cells();
		expect(name.dataset.label).toBeUndefined();
		expect(status.dataset.label).toBe("Status");
		expect(actions.dataset.label).toBeUndefined();
		expect(note.dataset.label).toBeUndefined();
	});

	it("keeps a heading's help tip out of the labels", () => {
		app = mount(TableFixture, { target: document.body, props: { stackLabels: true, tips: true } });
		flushSync();
		const [, status, actions] = cells();
		expect(status.dataset.label).toBe("Status");
		expect(actions.dataset.label).toBeUndefined();
	});

	it("labels rows added later", async () => {
		const props = $state({ stackLabels: true, rows: ["a"] });
		app = mount(TableFixture, { target: document.body, props });
		props.rows = ["a", "b"];
		flushSync();
		await new Promise((r) => setTimeout(r, 0)); // MutationObserver callbacks run as microtasks
		const labelled = cells().filter((c) => c.dataset.label === "Status");
		expect(labelled).toHaveLength(2);
	});
});
