// One connection's panel (Product Kit 9wg9): Defect Drainer for reports, Briefed's Gmail.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ConnectionPanel } from "../lib/components/connection/index.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	document.body.innerHTML = "";
});

const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const connect = () => q<HTMLButtonElement>("[data-connection=connect]");
const disconnect = () => q<HTMLButtonElement>("[data-connection=disconnect]");
const dialog = () => q("[role=alertdialog]");
const dialogButton = (text: string) => [...dialog()!.querySelectorAll("button")].find((b) => b.textContent!.trim() === text)!;

const words = {
	title: "Defect Drainer",
	statusText: "Connected",
	connectLabel: "Connect",
	disconnectLabel: "Disconnect",
	disconnectTitle: "Disconnect Defect Drainer?",
	disconnectMessage: "Reports can no longer be sent.",
	disconnectConfirmLabel: "Yes, disconnect",
	cancelLabel: "Keep it",
};

function show(more: Record<string, unknown> = {}) {
	const props = $state({ ...words, status: "connected", onconnect: vi.fn(), ondisconnect: vi.fn(), ...more } as Record<string, any>);
	app = mount(ConnectionPanel as never, { target: document.body, props } as never);
	flushSync();
	return props;
}
async function openConfirm() {
	disconnect()!.focus();
	disconnect()!.click();
	flushSync();
	await vi.waitFor(() => expect(dialog()).not.toBeNull());
}

describe("ConnectionPanel", () => {
	it("names the connection, its state and its details", () => {
		show({ description: "Where reports go.", details: [{ label: "Project", value: "Tutored" }, { label: "Project", value: "Again" }] });
		const panel = q("[data-slot=connection-panel]")!;
		expect(panel.dataset.status).toBe("connected");
		expect(document.getElementById(panel.getAttribute("aria-labelledby")!)).toBe(q("h2"));
		expect(q("[data-slot=connection-status]")!.getAttribute("role")).toBe("status");
		expect(q("[data-slot=connection-status]")!.textContent).toBe("Connected");
		expect([...document.querySelectorAll("dt, dd")].map((e) => e.textContent)).toEqual(["Project", "Tutored", "Project", "Again"]);
		expect(connect()).toBeNull();
		expect(disconnect()).not.toBeNull();
	});

	it("offers only Connect while disconnected, as a button or as a link that leaves the app", () => {
		const props = show({ status: "disconnected", level: 3, headingId: "dd" });
		expect(q("h3#dd")).not.toBeNull();
		expect(disconnect()).toBeNull();
		expect(q("dl")).toBeNull();
		connect()!.click();
		expect(props.onconnect).toHaveBeenCalledTimes(1);
		unmount(app!);
		show({ status: "disconnected", onconnect: undefined, connectHref: "/api/connections/dd/start" });
		expect(connect()!.tagName).toBe("A");
		expect(connect()!.getAttribute("href")).toBe("/api/connections/dd/start");
		expect(connect()!.hasAttribute("data-sveltekit-reload")).toBe(true);
	});

	it("ended: warns, and offers both connecting again and removing it", () => {
		const props = show({ status: "ended", connectLabel: "Connect again", note: "Defect Drainer ended it." });
		expect(q("[data-slot=notice]")!.dataset.tone).toBe("warning");
		expect(q("[data-slot=notice]")!.textContent!.trim()).toBe("Defect Drainer ended it.");
		expect(connect()!.textContent).toBe("Connect again");
		expect(disconnect()).not.toBeNull();
		props.status = "connected";
		flushSync();
		expect(q("[data-slot=notice]")).toBeNull();
		expect(q("[data-slot=connection-note]")!.textContent).toBe("Defect Drainer ended it.");
	});

	it("asks before it disconnects, and Cancel changes nothing and gives focus back", async () => {
		const props = show();
		await openConfirm();
		expect(dialog()!.textContent).toContain(words.disconnectTitle);
		expect(dialog()!.textContent).toContain(words.disconnectMessage);
		expect(props.ondisconnect).not.toHaveBeenCalled();
		dialogButton("Keep it").click();
		await vi.waitFor(() => expect(dialog()).toBeNull());
		expect(props.ondisconnect).not.toHaveBeenCalled();
		await vi.waitFor(() => expect(document.activeElement).toBe(disconnect()));
	});

	it("waits for the disconnect, then closes and focuses the heading", async () => {
		let done!: () => void;
		const ondisconnect = vi.fn(() => new Promise<void>((r) => (done = r)));
		const props = show({ ondisconnect });
		await openConfirm();
		dialogButton("Yes, disconnect").click();
		await tick();
		expect(ondisconnect).toHaveBeenCalledTimes(1);
		expect(dialogButton("Yes, disconnect").disabled).toBe(true);
		props.status = "disconnected";
		done();
		await vi.waitFor(() => expect(dialog()).toBeNull());
		await vi.waitFor(() => expect(document.activeElement).toBe(q("h2")));
	});

	it("a disconnect that failed closes the dialog, shows the error and keeps Disconnect", async () => {
		const props = show();
		props.ondisconnect = async () => {
			props.error = "Couldn't disconnect.";
		};
		flushSync();
		await openConfirm();
		dialogButton("Yes, disconnect").click();
		await vi.waitFor(() => expect(dialog()).toBeNull());
		expect(q("[data-slot=notice][role=alert]")!.textContent!.trim()).toBe("Couldn't disconnect.");
		await vi.waitFor(() => expect(document.activeElement).toBe(disconnect()));
	});

	it("disables its buttons while busy, a link too", () => {
		show({ status: "ended", busy: true });
		expect([connect()!.disabled, disconnect()!.disabled]).toEqual([true, true]);
		unmount(app!);
		show({ status: "disconnected", busy: true, onconnect: undefined, connectHref: "/start" });
		expect(connect()!.hasAttribute("href")).toBe(false);
	});

	it("shows every string as text", () => {
		const hostile = "<img src=x onerror=alert(1)>";
		show({ ...Object.fromEntries(Object.keys(words).map((k) => [k, hostile])), status: "ended", description: hostile, note: hostile, error: hostile, details: [{ label: hostile, value: hostile }] });
		expect(document.querySelectorAll("img")).toHaveLength(0);
		expect(q("dd")!.textContent).toBe(hostile);
	});
});
