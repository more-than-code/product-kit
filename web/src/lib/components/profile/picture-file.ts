import { cropSide, type Crop } from "./crop.js";

/** The side of the picture that is sent: sharp at twice the largest size the kit shows it. */
export const PICTURE_SIDE = 256;
export const PICTURE_TYPES = "image/png,image/jpeg,image/webp";

/** The working copy's shorter side: zoomed in all the way, the square still has the pixels that are sent. */
const WORK_SIDE = 1024;
/** A canvas over this width or height is blank on some phones. */
const CANVAS_MAX = 4096;

function context(canvas: HTMLCanvasElement): CanvasRenderingContext2D {
	const found = canvas.getContext("2d");
	if (!found) throw new Error("no canvas");
	found.imageSmoothingQuality = "high";
	return found;
}

/**
 * Opens a picture as a canvas, the right way up and no larger than the work needs: a phone's photo
 * takes 50 to 200 MB unpacked. It rejects for a file the browser cannot read as a picture. A canvas
 * and no `blob:` address, so a product's content security policy needs no change.
 */
export async function openPicture(file: Blob): Promise<HTMLCanvasElement> {
	const bitmap = await createImageBitmap(file, { imageOrientation: "from-image" });
	try {
		const { width, height } = bitmap;
		const scale = Math.min(1, WORK_SIDE / Math.min(width, height), CANVAS_MAX / Math.max(width, height));
		const canvas = document.createElement("canvas");
		canvas.width = Math.max(1, Math.round(width * scale));
		canvas.height = Math.max(1, Math.round(height * scale));
		context(canvas).drawImage(bitmap, 0, 0, canvas.width, canvas.height);
		return canvas;
	} finally {
		bitmap.close();
	}
}

/** Draws the chosen square over the whole of `target`, on white: a JPEG has no transparency. */
export function drawCrop(target: HTMLCanvasElement, picture: HTMLCanvasElement, crop: Crop): void {
	const side = cropSide(picture, crop);
	const onto = context(target);
	onto.fillStyle = "white";
	onto.fillRect(0, 0, target.width, target.height);
	onto.drawImage(picture, crop.x - side / 2, crop.y - side / 2, side, side, 0, 0, target.width, target.height);
}

/** The chosen square as the JPEG that is sent, about 30 KB. It is drawn anew, so it holds none of the photo's metadata. */
export function cutPicture(picture: HTMLCanvasElement, crop: Crop): Promise<Blob> {
	const canvas = document.createElement("canvas");
	canvas.width = canvas.height = PICTURE_SIDE;
	drawCrop(canvas, picture, crop);
	return new Promise((resolve, reject) => canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error("no picture"))), "image/jpeg", 0.9));
}
