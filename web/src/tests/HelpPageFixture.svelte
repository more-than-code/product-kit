<script lang="ts">
	import { HelpPage } from "../lib/components/help-page/index.js";

	type Link = { href: string; label: string };
	let { chats, reports }: { chats?: Link; reports?: Link } = $props();
</script>

{#snippet form()}<form aria-label="Send a report"></form>{/snippet}

{#snippet before()}<nav aria-label="Path"></nav>{/snippet}

<HelpPage {before} title="Help and feedback" subtitle="Tell us." {reports} {chats} {form} />
