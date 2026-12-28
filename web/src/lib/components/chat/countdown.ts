/** The time left as a clock: "4:12", "1:02:05"; a last part of a second still counts as one. */
export function countdown(ms: number): string {
	const seconds = Math.max(0, Math.ceil(ms / 1000));
	const two = (n: number) => String(n).padStart(2, "0");
	const minutes = Math.floor(seconds / 60);
	const clock = `${minutes % 60}:${two(seconds % 60)}`;
	return minutes < 60 ? clock : `${Math.floor(minutes / 60)}:${clock.padStart(5, "0")}`;
}
