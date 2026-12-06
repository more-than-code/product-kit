import { describe, expect, it, vi } from "vitest";
import { csrfFetch, withCsrf } from "../lib/index.js";

const H = "X-DD-CSRF";

describe("withCsrf", () => {
	it("leaves reads alone", () => {
		const init = { method: "GET", headers: { accept: "application/json" } };
		expect(withCsrf(H, init)).toBe(init);
		expect(withCsrf(H, undefined)).toBeUndefined();
		expect(withCsrf(H, { method: "head" })).toEqual({ method: "head" });
	});

	it("adds the header to every write, whatever the case of the method", () => {
		for (const method of ["POST", "PUT", "PATCH", "DELETE", "post", "OPTIONS"]) {
			const out = withCsrf(H, { method });
			expect(new Headers(out?.headers).get(H)).toBe("1");
			expect(out?.method).toBe(method);
		}
	});

	it("keeps the other headers and fields, and does not change the input", () => {
		const body = new FormData();
		const init: RequestInit = { method: "POST", headers: { "content-type": "application/json" }, body, credentials: "same-origin" };
		const out = withCsrf("x-skf-console", init)!;
		const h = new Headers(out.headers);
		expect(h.get("content-type")).toBe("application/json");
		expect(h.get("x-skf-console")).toBe("1");
		expect(out.body).toBe(body);
		expect(out.credentials).toBe("same-origin");
		expect(init.headers).toEqual({ "content-type": "application/json" });
	});

	it("accepts Headers and header pairs, and overwrites a header already set", () => {
		const a = withCsrf(H, { method: "POST", headers: new Headers({ [H]: "0", a: "1" }) });
		expect(new Headers(a?.headers).get(H)).toBe("1");
		expect(new Headers(a?.headers).get("a")).toBe("1");
		const b = withCsrf(H, { method: "DELETE", headers: [["b", "2"]] });
		expect(new Headers(b?.headers).get("b")).toBe("2");
		expect(new Headers(b?.headers).get(H)).toBe("1");
	});

	it("reads the method and headers of a Request when there is no init", () => {
		const req = new Request("http://localhost/v1/x", { method: "POST", headers: { a: "1" } });
		const out = withCsrf(H, undefined, req);
		expect(new Headers(out?.headers).get(H)).toBe("1");
		expect(new Headers(out?.headers).get("a")).toBe("1");
		expect(withCsrf(H, undefined, new Request("http://localhost/v1/x"))).toBeUndefined();
	});
});

describe("csrfFetch", () => {
	it("passes writes with the header and reads as they are to the fetch it wraps", async () => {
		const inner = vi.fn(async () => new Response("{}"));
		const f = csrfFetch("x-deploybot-console", inner);
		await f("/v1/projects");
		await f("/v1/projects", { method: "POST", body: "{}" });
		expect(inner).toHaveBeenCalledTimes(2);
		const [read, write] = inner.mock.calls as unknown as [string, RequestInit | undefined][];
		expect(read).toEqual(["/v1/projects", undefined]);
		expect(write[0]).toBe("/v1/projects");
		expect(new Headers(write[1]?.headers).get("x-deploybot-console")).toBe("1");
		expect(write[1]?.body).toBe("{}");
	});
});
