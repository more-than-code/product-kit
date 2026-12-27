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
export function playerPage({ film, cover, title, lang = "en", tracks = [] }: PlayerPage): Response {
	const track = (t: PlayerTrack) =>
		`<track kind="${t.kind ?? "captions"}" src="${escape(t.src)}" srclang="${escape(t.lang)}" label="${escape(t.label)}"${t.default ? " default" : ""}>`;
	const html = `<!doctype html>
<html lang="${escape(lang)}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>${escape(title)}</title>
<style>${STYLE}</style>
</head>
<body>
<video controls autoplay playsinline poster="${escape(cover)}" src="${escape(film)}" aria-label="${escape(title)}">${tracks.map(track).join("")}</video>
</body>
</html>
`;
	return new Response(html, { headers: { "content-type": "text/html" } });
}

function escape(text: string): string {
	return text.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;");
}
