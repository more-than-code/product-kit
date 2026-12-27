/** What part of a picture shows in the square: its middle, in the picture's pixels, and how far it is zoomed in. */
export type Crop = { x: number; y: number; zoom: number };
export type Size = { width: number; height: number };

export const ZOOM_MAX = 4;

const clamp = (value: number, min: number, max: number) => Math.min(Math.max(value, min), max);

/** The square's side in the picture's pixels. At zoom 1 it is as large as fits. */
export function cropSide({ width, height }: Size, { zoom }: Crop): number {
	return Math.min(width, height) / zoom;
}

/** The whole picture, in the middle. */
export function startCrop({ width, height }: Size): Crop {
	return { x: width / 2, y: height / 2, zoom: 1 };
}

/** The nearest crop with no edge outside the picture. */
export function fitCrop(size: Size, crop: Crop): Crop {
	const zoom = clamp(crop.zoom, 1, ZOOM_MAX);
	const half = cropSide(size, { ...crop, zoom }) / 2;
	return { zoom, x: clamp(crop.x, half, size.width - half), y: clamp(crop.y, half, size.height - half) };
}

/** Moves the picture under the square by parts of the square's side: 1 is all of it. */
export function moveCrop(size: Size, crop: Crop, right: number, down: number): Crop {
	const side = cropSide(size, crop);
	return fitCrop(size, { ...crop, x: crop.x - right * side, y: crop.y - down * side });
}
