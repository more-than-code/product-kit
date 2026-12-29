/** The longer side of a copy, unless the product asks for another. */
export const REPORT_COPY_SIDE = 2000;

const QUALITIES = [0.85, 0.7, 0.5];
/** A copy smaller than this shows nothing any more. */
const SMALLEST_SIDE = 200;

/**
 * A small JPEG copy of a picked picture, for a product that shows people the pictures they sent: the
 * right way up, on white where the picture is transparent, without its metadata, and at most
 * `maxBytes` long. It never rejects: null means that the browser cannot read the file or that no
 * copy fits, and the report goes without a copy.
 */
export async function copyPicture(file: Blob, { maxBytes, maxSide = REPORT_COPY_SIDE }: { maxBytes: number; maxSide?: number }): Promise<Blob | null> {
	let bitmap: ImageBitmap | undefined;
	try {
		bitmap = await createImageBitmap(file, { imageOrientation: "from-image" });
		const canvas = document.createElement("canvas");
		const context = canvas.getContext("2d");
		if (!context) return null;
		const longer = Math.max(bitmap.width, bitmap.height);
		const start = Math.min(maxSide, longer);
		for (let side = start; side === start || side >= SMALLEST_SIDE; side = Math.floor(side * 0.75)) {
			canvas.width = Math.max(1, Math.round((bitmap.width * side) / longer));
			canvas.height = Math.max(1, Math.round((bitmap.height * side) / longer));
			// A new size resets the context.
			context.imageSmoothingQuality = "high";
			context.fillStyle = "white";
			context.fillRect(0, 0, canvas.width, canvas.height);
			context.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
			for (const quality of QUALITIES) {
				const copy = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/jpeg", quality));
				if (!copy) return null;
				if (copy.size <= maxBytes) return copy;
			}
		}
		return null;
	} catch {
		return null;
	} finally {
		bitmap?.close();
	}
}
