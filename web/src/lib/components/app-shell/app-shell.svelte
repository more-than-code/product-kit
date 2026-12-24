<script lang="ts">
	import type { Snippet } from "svelte";
	import { cn } from "../../utils.js";
	import AppNav from "./app-nav.svelte";
	import { BAR_MAX, isCurrentPath, type NavItem } from "./app-nav.js";
	import { setInFrame } from "./frame.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The console's frame, arrangement only: a skip link, the header, the page navigation, `<main
	 * id="content">` and an optional footer, centred at `width`. The header is Deploybot's: the
	 * brand, then the product's org and project menus (`context`), then on the right the bell
	 * (`actions`) and the account menu (`account`); below 640 px it is one row that sticks to the
	 * top. The page navigation is `AppNav` (SKF's tabs, a bottom tab bar on phones); without `nav`
	 * there is none. `bare` leaves only the brand, for a page that asks for one decision. Start-up logic
	 * (who is signed in, which project) stays in the product's layout.
	 */
	let {
		brand,
		context,
		actions,
		account,
		children,
		footer,
		nav = [],
		pathname,
		isCurrent = isCurrentPath,
		barMax = BAR_MAX,
		navLabel,
		width = "wide",
		bare = false,
		skipLabel,
	}: {
		/** The logo or the product's name, usually a link home. */
		brand: Snippet;
		/** The product's org and project menus, after the brand. */
		context?: Snippet;
		/** Buttons before the account menu (the bell). */
		actions?: Snippet;
		/** The account menu (`AccountMenu`), at the right end. */
		account?: Snippet;
		children: Snippet;
		footer?: Snippet;
		nav?: readonly NavItem[];
		/** The current path (`page.url.pathname`), for the navigation's current page. */
		pathname: string;
		isCurrent?: (pathname: string, href: string) => boolean;
		barMax?: number;
		navLabel?: string;
		/**
		 * The frame's greatest width: `wide`, 1152 px, or `full` for a console whose tables need more.
		 * `6xl` is the older name of `wide`; `5xl`, 1024 px, is no longer a page width.
		 */
		width?: "wide" | "full" | "6xl" | "5xl";
		/**
		 * Only the brand and the page: no menus, bell, account menu, navigation or footer. The product's
		 * layout sets it on its decision pages (README, "Approve pages").
		 */
		bare?: boolean;
		skipLabel?: string;
	} = $props();

	setInFrame();
	const WIDTH = { wide: "max-w-6xl", "5xl": "max-w-5xl", "6xl": "max-w-6xl", full: "max-w-none" } as const;
	const hasNav = $derived(!bare && nav.length > 0);
</script>

<a
	class="focus:bg-background sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:px-3 focus:py-2"
	href="#content">{skipLabel ?? kitText("skip_to_content")}</a
>
<div class={cn("mx-auto flex min-h-dvh w-full min-w-0 flex-col px-4", WIDTH[width])} data-slot="app-shell">
	<header
		class="bg-background flex min-w-0 items-center gap-x-3 py-3 max-sm:sticky max-sm:top-0 max-sm:z-30 max-sm:-mx-4 max-sm:gap-x-1 max-sm:border-b max-sm:px-4 max-sm:py-1.5"
		data-slot="app-shell-header"
	>
		<div class="flex shrink-0 items-center max-sm:min-h-11">{@render brand()}</div>
		{#if context && !bare}
			<div class="flex min-w-0 items-center gap-x-1" data-slot="app-shell-context">{@render context()}</div>
		{/if}
		{#if (actions || account) && !bare}
			<div class="ml-auto flex shrink-0 items-center gap-x-1">
				{@render actions?.()}
				{@render account?.()}
			</div>
		{/if}
	</header>
	{#if !bare}<AppNav items={nav} {pathname} {isCurrent} {barMax} label={navLabel} />{/if}
	<main
		id="content"
		tabindex="-1"
		class={cn("min-w-0 flex-1 pt-6 pb-10 outline-none max-sm:pt-3", hasNav && !footer && "max-sm:pb-[calc(5rem+env(safe-area-inset-bottom))]")}
	>
		{@render children()}
	</main>
	{#if footer && !bare}
		<footer class={cn("text-muted-foreground border-t py-4 text-sm", hasNav && "max-sm:pb-[calc(5rem+env(safe-area-inset-bottom))]")}>
			{@render footer()}
		</footer>
	{/if}
</div>
