// Moving a project to another organization (Product Kit icb9).
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { orgErrorText } from "../lib/components/handle-field/index.js";
import { MoveProject, type MovePreview } from "../lib/components/move-project/index.js";

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const orgs = [{ id: "1", name: "acme" }, { id: "2", name: "ann", personal: true }];
const free: MovePreview = { people: 3, invites: 2, blockers: {}, name_taken: false };
const settle = async () => {
	for (let i = 0; i < 5; i++) await tick();
	await new Promise((r) => setTimeout(r, 0));
	flushSync();
};
const button = (text: string) => [...document.querySelectorAll("button")].find((b) => b.textContent?.trim() === text)!;
const dialog = () => document.querySelector("[role=alertdialog]");

function show(props: Record<string, unknown> = {}) {
	const all = {
		name: "web",
		orgs,
		preview: vi.fn(async () => free),
		move: vi.fn(async () => ({ warnings: [] })),
		onmoved: vi.fn(),
		blockerText: (kind: string, count: number) => `${count} × ${kind}`,
		...props,
	};
	app = mount(MoveProject as never, { target: document.body, props: all } as never);
	flushSync();
	return all;
}
async function choose(id = "1") {
	const select = document.querySelector("select")!;
	select.value = id;
	select.dispatchEvent(new Event("change", { bubbles: true }));
	flushSync();
	button("Move project").click();
	await settle();
}

describe("MoveProject", () => {
	it("says who does not follow before anything moves, then moves", async () => {
		const warnings = [{ code: "no_worker", message: "acme has no worker." }];
		const p = show({ move: vi.fn(async () => ({ warnings })), note: "Its jobs move with it." });
		expect(button("Move project").disabled).toBe(true);
		await choose();
		expect(p.preview).toHaveBeenCalledExactlyOnceWith("1");
		for (const text of ["Move web to acme?", "Its jobs move with it.", "People who lose access: 3", "stop working: 2"]) expect(dialog()?.textContent).toContain(text);
		expect(p.move).not.toHaveBeenCalled();
		button("Yes, move").click();
		await settle();
		expect(p.move).toHaveBeenCalledExactlyOnceWith("1");
		expect(p.onmoved).toHaveBeenCalledExactlyOnceWith("1", { warnings });
		expect(dialog()).toBeNull();
	});

	it("waits for the answer before it can be confirmed, and drops one that comes for an older dialog", async () => {
		const answers: ((p: MovePreview) => void)[] = [];
		show({ preview: () => new Promise((resolve) => answers.push(resolve)) });
		await choose("1");
		expect(dialog()?.textContent).toContain("Checking");
		expect(button("Yes, move").disabled).toBe(true);
		button("Cancel").click();
		await settle();
		await choose("2");
		answers[0]({ ...free, people: 9 });
		await settle();
		expect(dialog()?.textContent).toContain("Checking");
		answers[1]({ ...free, people: 0, invites: 0 });
		await settle();
		expect(dialog()?.textContent).toContain("Move web to Your account (ann)?");
		expect(dialog()?.textContent).toContain("Nobody loses access.");
		expect(dialog()?.textContent).not.toContain("stop working");
		expect(button("Yes, move").disabled).toBe(false);
	});

	it("shows what holds the project and cannot be confirmed", async () => {
		show({ preview: async () => ({ ...free, blockers: { jobs: 2, tokens: 0 }, name_taken: true }) });
		await choose();
		const alert = document.querySelector("[role=alert]")!;
		expect([...alert.querySelectorAll("li")].map((li) => li.textContent)).toEqual(["2 × jobs", "acme has a project with this name. Rename one of the two first."]);
		expect(button("Yes, move").disabled).toBe(true);
	});

	it.each([
		["an answer", { error: "project_move_blocked", blockers: { jobs: 1 }, name_taken: false }],
		["an error with a payload", Object.assign(new Error("409"), { code: "project_move_blocked", payload: { blockers: { jobs: 1 }, name_taken: false } })],
	])("shows what came to hold it since: %s", async (_, refusal) => {
		const p = show({ move: vi.fn().mockRejectedValue(refusal) });
		await choose();
		button("Yes, move").click();
		await settle();
		expect(document.querySelector("[role=alert]")?.textContent).toContain("1 × jobs");
		expect(button("Yes, move").disabled).toBe(true);
		expect(p.onmoved).not.toHaveBeenCalled();
	});

	it.each([{ error: "project_move_blocked" }, { error: "project_move_blocked", blockers: { jobs: 0 }, name_taken: false }])("says so when the refusal does not name what holds it: %j", async (refusal) => {
		show({ move: vi.fn().mockRejectedValue(refusal) });
		await choose();
		button("Yes, move").click();
		await settle();
		expect(document.querySelector("[role=alert]")?.textContent).toBe("Something holds the project here, so it can't move yet.");
	});

	it("keeps the dialog open on another refusal, and on a preview that fails", async () => {
		const preview = vi.fn().mockRejectedValueOnce(new Error("offline")).mockResolvedValue(free);
		show({ preview, move: vi.fn().mockRejectedValue({ error: "project_changed" }) });
		await choose();
		expect(document.querySelector("[role=alert]")?.textContent).toBe(orgErrorText(new Error("offline")));
		expect(button("Yes, move").disabled).toBe(true);
		button("Cancel").click();
		await settle();
		await choose();
		expect(document.querySelector("[role=alert]")).toBeNull();
		button("Yes, move").click();
		await settle();
		expect(document.querySelector("[role=alert]")?.textContent).toBe("The project has moved already or is gone. Reload the page.");
	});

	it("says why there is nothing to choose", () => {
		show({ orgs: [] });
		expect(document.body.textContent).toContain("only to another organization you own");
		expect(document.querySelector("select, button")).toBeNull();
	});
});

it("orgErrorText has a sentence for each refusal of a move", () => {
	const texts = ["project_same_org", "project_changed", "project_move_blocked", "something_else"].map((error) => orgErrorText({ error }));
	expect(new Set(texts).size).toBe(4);
});
