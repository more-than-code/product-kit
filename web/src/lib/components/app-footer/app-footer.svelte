<script lang="ts">
	import type { FooterLink } from "./app-footer.js";
	import { cn } from "../../utils.js";

	/**
	 * The foot of an app's pages: the product's own links, such as Privacy and Terms, then its contact
	 * email. It is the line of links only, for a frame's footer: `AppShell`'s `footer`, a side menu's
	 * `Sidebar.Footer`, or under a sign-in card (README, "The contact email in the footer").
	 */
	let {
		email,
		links = [],
		class: className,
	}: {
		/** The product's contact address, shown as it is and opened in the person's mail app. */
		email: string;
		links?: readonly FooterLink[];
		class?: string;
	} = $props();

	const LINK =
		"hover:text-foreground focus-visible:outline-ring inline-flex items-center rounded-sm underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-offset-2 max-sm:min-h-11";
</script>

<!-- A side menu folded to its icons has no room for an address. -->
<ul role="list" class={cn("text-muted-foreground flex flex-wrap gap-x-4 gap-y-2 text-sm group-data-[collapsible=icon]:hidden max-sm:gap-y-1", className)} data-slot="app-footer">
	{#each links as link (link.href)}
		<li><a href={link.href} class={LINK}>{link.label}</a></li>
	{/each}
	<li class="min-w-0"><a href="mailto:{email}" class={cn(LINK, "[overflow-wrap:anywhere]")}>{email}</a></li>
</ul>
