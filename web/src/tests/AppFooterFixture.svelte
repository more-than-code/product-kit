<script lang="ts">
	import { AppFooter, type FooterLink } from "../lib/components/app-footer/index.js";
	import { AppShell } from "../lib/components/app-shell/index.js";

	let { email = "help@example.com", links, bare = false }: { email?: string; links?: FooterLink[]; bare?: boolean } = $props();
</script>

<AppShell pathname="/" {bare}>
	{#snippet brand()}<a href="/">Product</a>{/snippet}
	{#snippet footer()}<AppFooter {email} {links} class="gap-x-6" />{/snippet}
	<h1>Page</h1>
</AppShell>
