<script lang="ts">
	import { HelpPage } from "../lib/components/help-page/index.js";

	let { chats, withReports = true }: { chats?: { href: string; label: string }; withReports?: boolean } = $props();
</script>

{#snippet form()}<form aria-label="Send a report"></form>{/snippet}
{#snippet reports()}<ul data-reports></ul>{/snippet}

{#snippet before()}<nav aria-label="Path"></nav>{/snippet}

<HelpPage {before} title="Help and feedback" subtitle="Tell us." {chats} {form} reportsTitle="My reports" reports={withReports ? reports : undefined} />
