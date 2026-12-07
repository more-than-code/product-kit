/** Copies `value` with `write` (the clipboard by default). True when the write succeeded. */
export async function copyText(
	value: string,
	write: (text: string) => Promise<void> = (text) => navigator.clipboard.writeText(text),
): Promise<boolean> {
	try {
		await write(value);
		return true;
	} catch {
		return false;
	}
}
