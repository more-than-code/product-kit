/** What the video's own page holds. */
export interface PlayerPage {
	/** The film, a path on the site such as `/video/pitch.mp4`. */
	film: string;
	/** The cover, the same picture `PitchVideo` shows. */
	cover: string;
	/** What the film is, the same words as `PitchVideo`'s `title`. */
	title: string;
	/** The language of `title`. */
	lang?: string;
	/** Captions or subtitles, WebVTT files on the site. */
	tracks?: readonly PlayerTrack[];
	/** Where the site serves `videoCountScript()`, such as `/video-count.js`, to count how far visitors watch. Leave out to count nothing. */
	script?: string;
}

export interface PlayerTrack {
	src: string;
	lang: string;
	/** What the browser's captions menu calls it, such as `English`. */
	label: string;
	kind?: "captions" | "subtitles";
	/** Shown from the start. */
	default?: boolean;
}

const STYLE = "html{height:100%;color-scheme:light}body{height:100%;margin:0}video{display:block;width:100%;height:100%}";

/**
 * The hash of the page's one style, for a site whose content security policy limits styles:
 * `style-src 'sha256-…'`.
 */
export const PLAYER_STYLE_HASH = "sha256-+Hv66NtmELcfYYTU7pM6wf/Z0iEv/jnVwXml8KBvgFU=";

/**
 * The page that `PitchVideo` opens in its frame when a visitor asks for the film: only the video, which
 * plays at once with the browser's own controls. A site serves it from a prerendered endpoint:
 *
 * ```js
 * // src/routes/video/player/+server.js
 * export const prerender = true;
 * export const GET = () => playerPage({ film: "/video/pitch.mp4", cover: "/video/cover.webp", title: "…" });
 * ```
 */
export function playerPage({ film, cover, title, lang = "en", tracks = [], script }: PlayerPage): Response {
	const track = (t: PlayerTrack) =>
		`<track kind="${t.kind ?? "captions"}" src="${escape(t.src)}" srclang="${escape(t.lang)}" label="${escape(t.label)}"${t.default ? " default" : ""}>`;
	const html = `<!doctype html>
<html lang="${escape(lang)}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>${escape(title)}</title>
<style>${STYLE}</style>${script ? `\n<script src="${escape(script)}" defer=""></script>` : ""}
</head>
<body>
<video controls autoplay playsinline poster="${escape(cover)}" src="${escape(film)}" aria-label="${escape(title)}">${tracks.map(track).join("")}</video>
</body>
</html>
`;
	return new Response(html, { headers: { "content-type": "text/html" } });
}

/**
 * Counts in the site's own GoatCounter how many visitors play the film and how much of it they watch: the
 * events `video-play`, `video-3s` … `video-45s` and `video-end`. The browser's own record of the parts it
 * played is the measure, so a part skipped, a pause and a part seen twice add nothing. GoatCounter's script
 * does not count inside a frame, so this calls the one on the page around it, which also keeps a visitor's
 * choice not to be counted. `videoCountScript()` sends its source, so it must use nothing from outside itself.
 */
export function countPlays(): void {
	const video = document.querySelector("video");
	// Null when the page is open on its own or in another site's frame: nothing there to count with.
	const page = frameElement?.ownerDocument.defaultView as (Window & { goatcounter?: { count?: (event: object) => void } }) | null | undefined;
	if (!video || !page) return;

	let left: { path: string; title: string; at?: number }[] = [
		{ path: "video-play", title: "Video: started", at: 0 },
		...[3, 10, 20, 30, 45].map((at) => ({ path: `video-${at}s`, title: `Video: watched ${at} seconds`, at })),
		{ path: "video-end", title: "Video: watched to the end" },
	];
	video.addEventListener("timeupdate", () => {
		// Missing while GoatCounter's script still loads, and for good where it is blocked.
		if (!page.goatcounter?.count) return;
		let seconds = 0;
		for (let i = 0; i < video.played.length; i++) seconds += video.played.end(i) - video.played.start(i);
		// The end is a second short of the whole: a film's sound and picture rarely stop together.
		const reached = left.filter(({ at = video.duration - 1 }) => seconds > 0 && seconds >= at);
		left = left.filter((step) => !reached.includes(step));
		for (const { path, title } of reached) page.goatcounter.count({ event: true, path, title, referrer: "" });
	});
}

/**
 * The script file for `playerPage`'s `script`. A site serves it from a prerendered endpoint:
 *
 * ```js
 * // src/routes/video-count.js/+server.js
 * export const prerender = true;
 * export const GET = () => videoCountScript();
 * ```
 */
export function videoCountScript(): Response {
	return new Response(`(${countPlays})();\n`, { headers: { "content-type": "text/javascript" } });
}

function escape(text: string): string {
	return text.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");
}
