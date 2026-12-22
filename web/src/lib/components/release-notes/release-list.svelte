<script lang="ts">
	import { cn } from "../../utils.js";
	import { inlineParts, releaseAnchor, releaseTitle, UNRELEASED, type Release } from "./changelog.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The What's new list: one section per release, newest first, with the release's title as an
	 * `h2`, its date and its changes, code spans in `<code>`. Each section's id is `releaseAnchor`
	 * (`v0.2.56`, `release-2026-12-06c`, `unreleased`), so a bell row can link to it. Words are
	 * props, so a product shows them in its own language. The page title and header are the page's.
	 */
	let {
		releases,
		unreleasedLabel,
		emptyText,
		formatDate = (iso: string) => iso,
		class: className,
	}: {
		releases: readonly Release[];
		/** The heading of the Unreleased entry, such as "On dev, not released yet". */
		unreleasedLabel?: string;
		emptyText?: string;
		/** Shows a `YYYY-MM-DD` date; the `<time>` keeps the ISO date. */
		formatDate?: (iso: string) => string;
		class?: string;
	} = $props();
</script>

<div data-slot="release-list" class={cn("flex flex-col gap-6", className)}>
	{#each releases as release (release.version)}
		{@const id = releaseAnchor(release.version)}
		<section {id} class="scroll-mt-20" aria-labelledby="release-{id}">
			<h2 id="release-{id}" class="text-base font-semibold">
				{release.version === UNRELEASED ? (unreleasedLabel ?? kitText("unreleased")) : releaseTitle(release.version)}
				{#if release.date}
					<span class="text-muted-foreground text-sm font-normal"><span aria-hidden="true">·</span> <time datetime={release.date}>{formatDate(release.date)}</time></span>
				{/if}
			</h2>
			<ul class="mt-2 list-disc space-y-1 pl-5 text-sm">
				{#each release.changes as change, i (i)}
					<li class="break-words">{#each inlineParts(change) as part, j (j)}{#if part.code}<code class="bg-muted rounded px-1 py-0.5 font-mono text-sm break-all">{part.text}</code>{:else}{part.text}{/if}{/each}</li>
				{/each}
			</ul>
		</section>
	{:else}
		<p class="text-muted-foreground text-sm">{emptyText ?? kitText("no_release_notes")}</p>
	{/each}
</div>
