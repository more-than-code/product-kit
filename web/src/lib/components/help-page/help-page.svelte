<script lang="ts">
	import type { Snippet } from "svelte";
	import { Button } from "../button/index.js";
	import { PageHeader } from "../page-header/index.js";

	/**
	 * Help and feedback, arrangement only: the title with the ways to the person's reports and chats
	 * beside it, and the report form in the first view. It has no button for the assistant, which is
	 * in the header, and lists neither the reports nor the chats: those lists grow, and each has a
	 * page of its own (`ReportList` under a `PageHeader`, and `ChatsPage`).
	 */
	let {
		title,
		subtitle,
		before,
		reports,
		chats,
		form,
	}: {
		title: string;
		subtitle?: string;
		/** Above the title: breadcrumbs. */
		before?: Snippet;
		/** The link to the reports the person sent, "My reports". Leave it out where the product takes no reports. */
		reports?: { href: string; label: string };
		/** The link to the person's chats, "My chats". Leave it out for a person without an assistant. */
		chats?: { href: string; label: string };
		/** `ReportCard`, or a `Notice` with the contact address where the product takes no reports. */
		form: Snippet;
	} = $props();
</script>

{#snippet actions()}
	{#if reports}<Button variant="outline" href={reports.href}>{reports.label}</Button>{/if}
	{#if chats}<Button variant="outline" href={chats.href}>{chats.label}</Button>{/if}
{/snippet}

<div data-slot="help-page" class="min-w-0">
	<PageHeader {title} {subtitle} {before} actions={(reports || chats) && actions} />
	<div class="max-w-prose min-w-0">{@render form()}</div>
</div>
