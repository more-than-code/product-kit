<script lang="ts">
	/**
	 * The product's film, about a minute with sound, so it plays only when the visitor asks. The whole cover
	 * is the `<summary>` of a `<details>`: a click, a tap, Enter and Space open it alike in every browser,
	 * with no JavaScript. (A cover laid over a `<video>` is not enough: Chrome ignores a tap on it.) Inside
	 * is a lazy frame, which loads only then: the site's `playerPage()`, whose video plays at once.
	 */
	let {
		player,
		cover,
		title,
		length,
		words,
		note,
		width = 1920,
		height = 1080,
		labels = {},
	}: {
		/** The page made with `playerPage()`, such as `/video/player`. */
		player: string;
		/** The cover picture: the film's first frame, so nothing jumps when it starts. */
		cover: string;
		/** What the film is, in a few words. */
		title: string;
		/** How long it is, such as `1:00`. */
		length: string;
		/** Everything the film says, one entry per paragraph. */
		words: readonly string[];
		/** A line under the film, such as "The people and numbers are made up." */
		note?: string;
		/** The cover's size in pixels. The film fills 16:9 either way. */
		width?: number;
		height?: number;
		/** The words in the page's language. */
		labels?: Partial<Record<"watch" | "read", string>>;
	} = $props();

	const text = $derived({ watch: "Watch the video", read: "Read what the video says", ...labels });
</script>

<div class="kit-pitch-video" data-site-video>
	<details class="player">
		<summary>
			<img src={cover} alt="" {width} {height} fetchpriority="high" />
			<span class="play"
				><svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true"><path d="M3 1.2v13.6L14.2 8z" /></svg><span class="watch">{text.watch}</span>
				<span class="length">{length}</span></span
			>
		</summary>
		<iframe src={player} {title} loading="lazy" allow="autoplay; fullscreen; picture-in-picture" allowfullscreen></iframe>
	</details>
	{#if note}<p class="note">{note}</p>{/if}
	<details class="read">
		<summary>{text.read}</summary>
		<div class="words">
			{#each words as paragraph, i (i)}<p>{paragraph}</p>{/each}
		</div>
	</details>
</div>

<style>
	.kit-pitch-video {
		min-width: 0;
	}
	summary {
		cursor: pointer;
	}
	.player {
		position: relative;
		isolation: isolate;
		box-sizing: border-box;
		overflow: hidden;
		aspect-ratio: 16 / 9;
		container-type: inline-size;
		border: 1px solid var(--site-border);
		border-radius: var(--site-video-radius, 12px);
		color-scheme: light; /* the player's page too: a frame of another scheme gets an opaque backdrop */
	}
	.player summary {
		position: absolute;
		inset: 0;
		display: grid;
		list-style: none;
	}
	.player summary::-webkit-details-marker {
		display: none;
	}
	.player summary:focus-visible {
		outline: 3px solid var(--site-primary);
		outline-offset: -5px;
	}
	/* Playing: the cover stays behind the frame while it loads, and is no control any more. */
	.player[open] summary {
		visibility: hidden;
	}
	.player[open] img {
		visibility: visible;
	}
	img,
	iframe {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		border: 0;
	}
	img {
		max-width: none;
		object-fit: cover;
	}
	/* Not laid out while the cover shows, so the lazy frame loads only when the visitor asks. (A browser with
	   JavaScript switched off loads lazy frames at once: the film then waits for a second press.) */
	.player:not([open]) iframe {
		display: none;
	}
	/* Sized by the cover, so it stays on the free part of the picture a site put it on. */
	.play {
		position: relative;
		display: inline-flex;
		align-items: center;
		gap: 0.6em;
		place-self: var(--site-play-place, center);
		margin: var(--site-play-margin, 0);
		padding: 0.65em 1.2em;
		border-radius: 999px;
		background: var(--site-primary);
		color: var(--site-on-primary);
		font-size: clamp(0.75rem, 2cqw, 1.125rem);
		font-weight: 600;
		line-height: 1.3;
		white-space: nowrap;
	}
	.play svg {
		width: 0.9em;
		height: 0.9em;
	}
	.player summary:hover .play {
		background: color-mix(in srgb, var(--site-primary) 88%, var(--site-fg));
	}
	.length {
		font-weight: 400;
		font-variant-numeric: tabular-nums;
	}
	.note {
		margin: 8px 0 0;
		color: var(--site-muted);
		font-size: 0.875rem;
	}
	.read {
		color: var(--site-muted);
		font-size: 0.875rem;
	}
	.read summary {
		width: fit-content;
		padding: 12px 0;
		line-height: 20px;
		text-decoration: underline;
		text-underline-offset: 3px;
	}
	.read summary:hover {
		color: var(--site-fg);
	}
	.words {
		max-width: 44rem;
		padding-bottom: 8px;
		color: var(--site-fg);
		font-size: 1rem;
		line-height: 1.6;
	}
	.words p {
		margin: 0 0 8px;
	}
	/* On a small cover the button keeps its sign and the length; the whole cover is what a thumb hits. */
	@container (max-width: 480px) {
		.watch {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
	}
</style>
