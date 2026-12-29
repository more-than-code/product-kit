// The small copy of a report's picture. jsdom has neither a canvas nor createImageBitmap, so both are stand-ins.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { copyPicture, REPORT_COPY_SIDE } from "../lib/components/report-card/index.js";

let bitmap = { width: 4000, height: 3000, close: vi.fn() };
const opens = vi.fn(async (_file: Blob, _options?: ImageBitmapOptions) => bitmap);
/** What was drawn and encoded, in order. */
let steps: string[] = [];
/** The bytes of a copy of this size and quality. */
let bytes = (_width: number, _height: number, _quality: number) => 100;

beforeEach(() => {
	bitmap = { width: 4000, height: 3000, close: vi.fn() };
	steps = [];
	bytes = () => 100;
	opens.mockClear();
	vi.stubGlobal("createImageBitmap", opens);
	vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(function (this: HTMLCanvasElement) {
		return {
			set fillStyle(colour: string) {
				steps.push(colour);
			},
			fillRect: (...a: number[]) => steps.push(`fill ${a}`),
			drawImage: (_from: unknown, ...a: number[]) => steps.push(`draw ${a}`),
		} as never;
	});
	vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation(function (this: HTMLCanvasElement, done, type, quality) {
		steps.push(`${type} ${quality}`);
		done(new Blob(["x".repeat(bytes(this.width, this.height, quality!))], { type }));
	});
});
afterEach(() => {
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

const file = new Blob(["x"]);

it("draws the picture the right way up, on white, at most 2,000 pixels on the longer side", async () => {
	const copy = await copyPicture(file, { maxBytes: 100 });
	expect(copy!.type).toBe("image/jpeg");
	expect(opens).toHaveBeenCalledExactlyOnceWith(file, { imageOrientation: "from-image" });
	expect(REPORT_COPY_SIDE).toBe(2000);
	expect(steps).toEqual(["white", "fill 0,0,2000,1500", "draw 0,0,2000,1500", "image/jpeg 0.85"]);
	expect(bitmap.close).toHaveBeenCalledOnce();
});

it("does not enlarge a small picture, and keeps a line one pixel high", async () => {
	bitmap = { width: 30, height: 40, close: vi.fn() };
	await copyPicture(file, { maxBytes: 100 });
	expect(steps[2]).toBe("draw 0,0,30,40");
	bitmap = { width: 9000, height: 1, close: vi.fn() };
	steps = [];
	await copyPicture(file, { maxBytes: 100, maxSide: 300 });
	expect(steps[2]).toBe("draw 0,0,300,1");
});

it("compresses more, then draws smaller, until the copy fits", async () => {
	bytes = (width, _height, quality) => (width > 1500 || quality > 0.7 ? 101 : 100);
	const copy = await copyPicture(file, { maxBytes: 100 });
	expect(copy!.size).toBe(100);
	expect(steps.filter((s) => /^(draw|image)/.test(s))).toEqual([
		"draw 0,0,2000,1500",
		"image/jpeg 0.85",
		"image/jpeg 0.7",
		"image/jpeg 0.5",
		"draw 0,0,1500,1125",
		"image/jpeg 0.85",
		"image/jpeg 0.7",
	]);
});

it("answers null, and never rejects, when there is no copy to be had", async () => {
	bytes = () => 101;
	expect(await copyPicture(file, { maxBytes: 100 })).toBeNull();
	expect(bitmap.close).toHaveBeenCalledOnce();

	opens.mockRejectedValueOnce(new DOMException("not a picture", "InvalidStateError"));
	expect(await copyPicture(file, { maxBytes: 100 })).toBeNull();

	vi.mocked(HTMLCanvasElement.prototype.toBlob).mockImplementationOnce((done) => done(null));
	expect(await copyPicture(file, { maxBytes: 100 })).toBeNull();

	vi.mocked(HTMLCanvasElement.prototype.getContext).mockReturnValueOnce(null);
	expect(await copyPicture(file, { maxBytes: 100 })).toBeNull();
});
