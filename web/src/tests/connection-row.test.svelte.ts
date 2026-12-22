// One connection as a row (Product Kit hz8n): Briefed's Gmail on Connected apps.
import { flushSync, mount, tick, unmount } from "svelte";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ConnectionRow } from "../lib/components/connection/index.js";
import { forcePhone, phone } from "../lib/phone.js";

let app: Record<string, unknown> | undefined;
afterEach(() => {
	if (app) unmount(app);
	app = undefined;
	forcePhone(null);
	document.body.innerHTML = "";
});

const q = <T extends Element = HTMLElement>(s: string) => document.querySelector<T & HTMLElement>(s);
const connect = () => q<HTMLButtonElement>("[data-connection=connect]");
const menu = () => q<HTMLButtonElement>("[data-row-menu]");
const dialog = () => q("[role=alertdialog]");
const dialogButton = (text: string) => [...dialog()!.querySelectorAll("button")].find((b) => b.textContent!.trim() === text)!;

const words = {
	title: "Gmail",
	statusText: "Connected",
	connectLabel: "Connect",
	menuLabel: "More actions for Gmail",
	disconnectLabel: "Disconnect",
	disconnectTitle: "Disconnect Gmail?",
	disconnectMessage: "Your mail can no longer be read.",
	disconnectConfirmLabel: "Yes, disconnect",
	cancelLabel: "Keep it",
};

function show(more: Record<string, unknown> = {}) {
	const props = $state({ ...words, status: "connected", onconnect: vi.fn(), ondisconnect: vi.fn(), ...more } as Record<string, any>);
	app = mount(ConnectionRow as never, { target: document.body, props } as never);
	flushSync();
	return props;
}
/** Opens the menu, chooses Disconnect, and waits for the question. */
async function askDisconnect() {
	menu()!.focus();
	if (phone.current) menu()!.click();
	else menu()!.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, pointerType: "mouse" }));
	await vi.waitFor(() => expect(q("[data-menu-key=disconnect]")).not.toBeNull());
	const item = q("[data-menu-key=disconnect]")!;
	item.dispatchEvent(new PointerEvent("pointerup", { bubbles: true }));
	item.click();
	await vi.waitFor(() => expect(dialog()).not.toBeNull());
}

describe("ConnectionRow", () => {
	it("names the connection, its state and what it is for", () => {
		show({ description: "Reads your job mail.", note: "sam@example.com" });
		const row = q("[data-slot=connection-row]")!;
		expect(row.dataset.status).toBe("connected");
		expect(document.getElementById(row.getAttribute("aria-labelledby")!)).toBe(q("h3"));
		expect(q("[data-slot=connection-status]")!.getAttribute("role")).toBe("status");
		expect(q("[data-slot=connection-status]")!.textContent).toBe("Connected");
		expect(q("[data-slot=connection-description]")!.textContent).toBe("Reads your job mail.");
		expect(q("[data-slot=connection-note]")!.textContent).toBe("sam@example.com");
	});

	it("shows Connect alone, the menu alone, or both when the connection ended", () => {
		const props = show({ status: "disconnected" });
		expect([connect() !== null, menu() !== null]).toEqual([true, false]);
		props.status = "connected";
		flushSync();
		expect([connect() !== null, menu() !== null]).toEqual([false, true]);
		props.status = "ended";
		props.connectLabel = "Reconnect";
		flushSync();
		expect(connect()!.textContent).toBe("Reconnect");
		expect(menu()!.getAttribute("aria-label")).toBe("More actions for Gmail");
	});

	it("connects through a button, or a link that leaves the app, described by the row's name", () => {
		const props = show({ status: "disconnected", headingId: "gmail" });
		expect(connect()!.getAttribute("aria-describedby")).toBe("gmail");
		connect()!.click();
		expect(props.onconnect).toHaveBeenCalledTimes(1);
		unmount(app!);
		show({ status: "disconnected", onconnect: undefined, connectHref: "/api/connections/gmail/start" });
		expect(connect()!.getAttribute("href")).toBe("/api/connections/gmail/start");
		expect(connect()!.hasAttribute("data-sveltekit-reload")).toBe(true);
	});

	it.each([false, true])("asks before it disconnects, and Cancel gives focus back to the menu (phone: %s)", async (onPhone) => {
		forcePhone(onPhone);
		const props = show();
		await askDisconnect();
		expect(dialog()!.textContent).toContain(words.disconnectMessage);
		dialogButton("Keep it").click();
		await vi.waitFor(() => expect(dialog()).toBeNull());
		expect(props.ondisconnect).not.toHaveBeenCalled();
		await vi.waitFor(() => expect(document.activeElement).toBe(menu()));
	});

	it("waits for the disconnect, then closes and focuses the name", async () => {
		let done!: () => void;
		const props = show({ ondisconnect: vi.fn(() => new Promise<void>((r) => (done = r))) });
		await askDisconnect();
		dialogButton("Yes, disconnect").click();
		await tick();
		expect(props.ondisconnect).toHaveBeenCalledTimes(1);
		expect(dialogButton("Yes, disconnect").disabled).toBe(true);
		props.status = "disconnected";
		done();
		await vi.waitFor(() => expect(dialog()).toBeNull());
		await vi.waitFor(() => expect(document.activeElement).toBe(q("h3")));
	});

	it("shows a disconnect that failed and keeps the menu", async () => {
		const props = show();
		props.ondisconnect = async () => {
			props.error = "Couldn't disconnect.";
		};
		flushSync();
		await askDisconnect();
		dialogButton("Yes, disconnect").click();
		await vi.waitFor(() => expect(dialog()).toBeNull());
		expect(q("[data-slot=notice][role=alert]")!.textContent!.trim()).toBe("Couldn't disconnect.");
		expect(menu()).not.toBeNull();
	});

	it("disables the button and the menu while busy", () => {
		show({ status: "ended", busy: true });
		expect([connect()!.disabled, menu()!.disabled]).toEqual([true, true]);
	});

	it("shows every string as text", () => {
		const hostile = "<img src=x onerror=alert(1)>";
		show({ ...Object.fromEntries(Object.keys(words).map((k) => [k, hostile])), status: "ended", description: hostile, note: hostile, error: hostile });
		expect(document.querySelectorAll("img")).toHaveLength(0);
	});
});
