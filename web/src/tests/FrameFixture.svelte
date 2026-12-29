<script lang="ts">
	import Bell from "@lucide/svelte/icons/bell";
	import Folder from "@lucide/svelte/icons/folder";
	import { AppShell, type HeaderAssistant, type NavItem } from "../lib/components/app-shell/index.js";
	import { AccountMenu, type AccountLink } from "../lib/components/account-menu/index.js";
	import type { Theme } from "../lib/components/theme/index.js";

	let {
		nav = [],
		pathname = "/",
		user = { name: "Ada Lovelace", detail: "ada@example.com", avatarUrl: null },
		links = [],
		assistant,
		theme,
		onsignout = () => {},
		withFooter = false,
		bare = false,
	}: {
		nav?: NavItem[];
		pathname?: string;
		user?: { name: string; detail?: string; avatarUrl?: string | null };
		links?: AccountLink[];
		assistant?: HeaderAssistant;
		theme?: Theme;
		onsignout?: () => void;
		withFooter?: boolean;
		bare?: boolean;
	} = $props();
	void Folder;
</script>

{#snippet brand()}<a href="/" data-brand>Product</a>{/snippet}
{#snippet context()}<button type="button" data-context>Project ▾</button>{/snippet}
{#snippet actions()}<button type="button" aria-label="Notifications"><Bell class="size-5" /></button>{/snippet}
{#snippet account()}<AccountMenu {user} {links} {theme} {onsignout} />{/snippet}
{#snippet footer()}<a href="/privacy">Privacy</a>{/snippet}

<AppShell {brand} {context} {assistant} {actions} {account} {nav} {pathname} {bare} width="wide" footer={withFooter ? footer : undefined}>
	<h1>Page</h1>
</AppShell>
