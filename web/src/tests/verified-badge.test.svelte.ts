// The badge of a verified organization (Product Kit ksap). It opens as HelpTip does: help-tip.test.svelte.ts.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it } from "vitest";
import { setKitTable } from "../lib/components/i18n/kit-text.svelte.js";
import { en } from "../lib/components/i18n/kit-en.js";
import { zhCN } from "../lib/components/i18n/kit-zh-cn.js";
import { VerifiedBadge, type Verified } from "../lib/components/verified-badge/index.js";

let app: Record<string, unknown> | undefined;
afterEach(async () => {
	if (app) await unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const show = (verified?: Verified | null) => {
	app = mount(VerifiedBadge, { target: document.body, props: { verified } });
	flushSync();
	return document.querySelector<HTMLElement>("[data-slot=help-tip]");
};

describe("VerifiedBadge", () => {
	it.each<[Verified, string]>([
		[{ kind: "github", name: "microsoft" }, "Verified: owns github.com/microsoft"],
		[{ kind: "operator", by: "Skill Forge" }, "Verified by Skill Forge"],
	])("says what was proved: %j", async (verified, text) => {
		const badge = show(verified)!;
		expect(badge.getAttribute("aria-label")).toBe("Verified");
		expect(badge.getAttribute("aria-description")).toBe(text);
		expect(badge.querySelectorAll("svg")).toHaveLength(1);
		expect(badge.querySelector("svg")!.dataset.slot).toBe("verified-badge");
		badge.click();
		await tick();
		flushSync();
		expect(document.querySelector("[data-slot=help-tip-content]")!.textContent!.trim()).toBe(text);
	});

	it("says it in Chinese", () => {
		setKitTable(zhCN);
		try {
			expect(show({ kind: "github", name: "microsoft" })!.getAttribute("aria-description")).toBe("已认证：拥有 github.com/microsoft");
		} finally {
			setKitTable(en);
		}
	});

	it.each([null, undefined])("shows nothing when not verified (%s)", (verified) => {
		expect(show(verified)).toBeNull();
		expect(document.body.textContent).toBe("");
	});
});
