<script lang="ts">
	import type { Snippet } from "svelte";
	import { Button } from "../button/index.js";
	import { PageHeader } from "../page-header/index.js";

	/**
	 * Help and feedback, arrangement only: the title with the way to the person's chats beside it, the
	 * report form in the first view, and the reports they sent. It has no button for the assistant,
	 * which is in the header, and does not list the chats: that list grows, and has a page of its own
	 * (`ChatsPage`).
	 */
	const uid = $props.id();
	let {
		title,
		subtitle,
		before,
		chats,
		form,
		reportsTitle,
		reports,
	}: {
		title: string;
		subtitle?: string;
		/** Above the title: breadcrumbs. */
		before?: Snippet;
		/** The link to the person's chats, "My chats". Leave it out for a person without an assistant. */
		chats?: { href: string; label: string };
		/** `ReportCard`, or a `Notice` with the contact address where the product takes no reports. */
		form: Snippet;
		/** The heading over `reports`: "My reports". */
		reportsTitle?: string;
		/** `ReportList`. */
		reports?: Snippet;
	} = $props();
</script>

{#snippet actions()}
	{#if chats}<Button variant="outline" href={chats.href}>{chats.label}</Button>{/if}
{/snippet}

<div data-slot="help-page" class="min-w-0">
	<!-- The subtitle stands under the header, so that on a phone the button has room beside the title. -->
	<PageHeader {title} {before} actions={chats && actions} class={subtitle ? "mb-1" : undefined} />
	{#if subtitle}<p class="text-muted-foreground mb-6 text-sm">{subtitle}</p>{/if}
	<div class="grid max-w-prose grid-cols-1 gap-8">
		<div class="min-w-0">{@render form()}</div>
		{#if reports}
			<section class="grid min-w-0 grid-cols-1 gap-3" aria-labelledby={reportsTitle ? `${uid}-reports` : undefined}>
				{#if reportsTitle}<h2 id="{uid}-reports" class="text-base font-medium">{reportsTitle}</h2>{/if}
				{@render reports()}
			</section>
		{/if}
	</div>
</div>
