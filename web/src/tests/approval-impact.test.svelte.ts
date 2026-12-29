// What an approval touches, at a glance: ApprovalLevel, ApprovalTouches, ApprovalEffects, ApprovalClaim.
import { flushSync, mount, unmount, type Component } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import {
	APPROVAL_TOUCHES,
	ApprovalClaim,
	ApprovalEffects,
	ApprovalLevel,
	ApprovalTouches,
	type ApprovalImpact,
} from "../lib/components/approval/index.js";
import { createI18n } from "../lib/components/i18n/index.js";
import ApprovalFixture from "./ApprovalFixture.svelte";
import ConsentFixture from "./ConsentFixture.svelte";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
	localStorage.clear();
});

const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const all = (s: string) => [...document.querySelectorAll<HTMLElement>(s)];
const slots = () => all("[data-slot^=approval-]").map((e) => e.dataset.slot);

function show<P extends Record<string, unknown>>(component: Component<any>, initial: P): P {
	const props = $state(initial);
	app = mount(component, { target: document.body, props });
	flushSync();
	return props;
}

const hostile = '<script>alert(1)</script> <img src=x onerror=alert(1)> [click](https://evil.example) https://evil.example';
const expectText = () => {
	expect(document.body.textContent).toContain(hostile);
	expect(document.querySelector("script, img, a")).toBeNull();
};

/** Five touches, one of each kind of answer. */
const permission: ApprovalImpact = {
	severity: "medium",
	kind: "Permission",
	reason: "Gives a project power on a machine",
	touches: { access: true, host_files: false, programs: false, secrets: false, data: false },
};

describe("ApprovalLevel", () => {
	it("says the level in a word and a shape of its own, with the kind and the reason", () => {
		const props = show(ApprovalLevel, { impact: permission });
		expect(q("[data-slot=approval-level]")!.dataset.severity).toBe("medium");
		expect(all("p").map((p) => p.textContent)).toEqual(["Medium · Permission", "Gives a project power on a machine"]);

		const shapes = new Set<string>();
		for (const [severity, word] of [["low", "Low"], ["medium", "Medium"], ["high", "High"]] as const) {
			props.impact = { severity, reason: "Why", touches: {} };
			flushSync();
			expect(q("p")!.textContent).toBe(word);
			shapes.add(q("svg")!.innerHTML);
		}
		expect(shapes.size).toBe(3);
		expect(q("svg")!.getAttribute("aria-hidden")).toBe("true");
	});

	it("shows a level it does not know as High", () => {
		show(ApprovalLevel, { impact: { severity: "critical", reason: "New" } });
		expect(q("[data-slot=approval-level]")!.dataset.severity).toBe("high");
		expect(q("p")!.textContent).toBe("High");
	});

	it("shows the product's words as text", () => {
		show(ApprovalLevel, { impact: { severity: "low", kind: hostile, reason: hostile } });
		expectText();
	});
});

describe("ApprovalTouches", () => {
	const strip = () => all("[data-touch]").map((e) => [e.dataset.touch, e.dataset.touched]);

	it("shows the whole strip in the kit's order, whatever order it is given in", () => {
		show(ApprovalTouches, { impact: { severity: "high", touches: { data: true, secrets: false, access: false, programs: true, host_files: false } } });
		expect(strip()).toEqual([
			["access", "false"],
			["host_files", "false"],
			["programs", "true"],
			["secrets", "false"],
			["data", "true"],
		]);
		expect(q("[data-slot=approval-untouched]")!.textContent!.trim()).toBe("Not touched: Access, Host files, Secrets.");
	});

	it("names each touch once to a screen reader: the lit ones in the list, the others in the line", () => {
		show(ApprovalTouches, { impact: permission });
		expect(document.getElementById(q("ul")!.getAttribute("aria-labelledby")!)!.textContent).toBe("What it touches");
		expect(all("li:not([aria-hidden])").map((e) => e.textContent!.trim())).toEqual(["Access"]);
	});

	it("tells a rule from a skill, by the icon and the name", () => {
		show(ApprovalTouches, { impact: { severity: "medium", touches: { rules: true, skills: false } } });
		expect(strip()).toEqual([
			["skills", "false"],
			["rules", "true"],
		]);
		const [skill, rule] = all("li").map((e) => e.querySelector("svg")!.innerHTML);
		expect(rule).not.toBe(skill);
		expect(q("li[data-touched=true]")!.textContent!.trim()).toBe("Rules");
		expect(q("[data-slot=approval-untouched]")!.textContent!.trim()).toBe("Not touched: Skills.");
	});

	it("strikes out only an explicit false, and has a name for every touch", () => {
		show(ApprovalTouches, { impact: { severity: "low", touches: Object.fromEntries(APPROVAL_TOUCHES.map((touch) => [touch, undefined])) } });
		expect(strip()).toEqual(APPROVAL_TOUCHES.map((touch) => [touch, "true"]));
		expect(all("li").map((e) => e.textContent!.trim())).toEqual(["Access", "Host files", "Programs", "Secrets", "Data", "Sharing", "Skills", "Rules"]);
		expect(q("[data-slot=approval-untouched]")).toBeNull();
	});
});

describe("ApprovalEffects", () => {
	it("keeps every row, and says Nothing where nothing happens", () => {
		show(ApprovalEffects, {
			effects: [
				{ key: "records", label: "Changes in Example", headline: "One permission", detail: "Now: no access.", mark: 1 },
				{ key: "host", label: "Writes on the host", headline: null, detail: "The policy file stays as it is." },
				{ key: "lasts", label: "Lasts", headline: "Until someone removes it", mark: "time" },
			],
		});
		expect(q("p")!.textContent).toBe("What approving does");
		expect(all("[data-effect]").map((e) => [e.dataset.effect, e.dataset.nothing])).toEqual([
			["records", "false"],
			["host", "true"],
			["lasts", "false"],
		]);
		expect(all("dd > span:first-child").map((e) => e.textContent)).toEqual(["One permission", "Nothing", "Until someone removes it"]);
		expect(q("[data-effect=host] dd")!.textContent).toContain("The policy file stays as it is.");
		expect(q("[data-effect=records] dt [aria-hidden]")!.textContent!.trim()).toBe("1");
	});

	it("shows every string as text", () => {
		show(ApprovalEffects, { title: hostile, effects: [{ key: "a", label: hostile, headline: hostile, detail: hostile }] });
		expectText();
	});
});

describe("ApprovalClaim", () => {
	it("sets the words apart, with who wrote them and that nobody checked", () => {
		show(ApprovalClaim, { text: "  ARM64 install test\n" });
		expect(q("blockquote")!.textContent).toBe("ARM64 install test");
		expect(all("p").map((p) => p.textContent)).toEqual(["What the agent says it is for", "Written by the agent. Nobody has checked it."]);
	});

	it.each([undefined, null, "", "  "])("says so when there is no reason (%j)", (text) => {
		show(ApprovalClaim, { text, by: "Claude" });
		expect(q("blockquote")).toBeNull();
		expect(all("p").map((p) => p.textContent)).toEqual(["What Claude says it is for", "No reason was given."]);
	});

	it("shows the words as text", () => {
		show(ApprovalClaim, { text: hostile, by: hostile });
		expectText();
	});

	it("shows characters that print nothing or turn the line around as their codes", () => {
		show(ApprovalClaim, { text: "Run \u202etxt.exe\u200b", by: "Clau\u200bde\u202e" });
		expect(q("blockquote")!.textContent).toBe("Run U+202Etxt.exeU+200B");
		expect(all("p").map((p) => p.textContent)).toEqual(["What ClauU+200BdeU+202E says it is for", "Written by ClauU+200BdeU+202E. Nobody has checked it."]);
	});

	it("does the same in a title of the product's own", () => {
		show(ApprovalClaim, { text: null, title: "What \u202eClaude wants" });
		expect(q("p")!.textContent).toBe("What U+202EClaude wants");
	});
});

describe("the cards' impact", () => {
	it("ApprovalCard shows the level first and the touches after who, only while it waits", () => {
		localStorage.setItem("product-kit.approval-view", "full");
		const props = show(ApprovalFixture, { impact: permission, status: "pending" });
		expect(slots()).toEqual(["approval-card", "approval-level", "approval-who", "approval-touches", "approval-untouched", "approval-status", "approval-fields", "approval-view-toggle"]);
		props.status = "approved";
		flushSync();
		expect(q("[data-slot=approval-level]")).toBeNull();
		expect(q("[data-slot=approval-touches]")).toBeNull();
	});

	it("ConsentCard shows both and follows what is picked", () => {
		const props = show(ConsentFixture, { impact: permission });
		expect(slots()).toEqual(["approval-level", "approval-who", "approval-touches", "approval-untouched", "approval-view-toggle"]);
		props.impact = { ...permission, severity: "low" };
		flushSync();
		expect(q("[data-slot=approval-level]")!.dataset.severity).toBe("low");
	});
});

it("speaks Chinese", async () => {
	const i18n = createI18n({ key: "test.locale", base: { a: "a" }, locales: { "zh-CN": { a: "a" } } });
	try {
		await i18n.setLocale("zh-CN");
		show(ApprovalTouches, { impact: permission });
		expect(q("[data-slot=approval-untouched]")!.textContent!.trim()).toBe("不涉及：主机文件、程序、密钥、数据。");
	} finally {
		await i18n.setLocale("en");
	}
});
