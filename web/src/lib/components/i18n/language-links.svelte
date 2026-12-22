<script lang="ts">
	import type { HTMLAttributes } from "svelte/elements";
	import Check from "@lucide/svelte/icons/check";
	import ChevronDown from "@lucide/svelte/icons/chevron-down";
	import Languages from "@lucide/svelte/icons/languages";
	import { cn } from "../../utils.js";
	import type { LanguageLink } from "./language-links.js";
	import { kitText } from "./kit-text.svelte.js";

	/**
	 * The language switch for a site with one page per language (a landing page): the same look as
	 * `LanguageSwitch`, and each language is a link. A `<details>`, so it works in a prerendered page
	 * that ships no JavaScript; with JavaScript, Escape, a press outside and a chosen link close it too.
	 */
	let {
		languages,
		current,
		label,
		align = "end",
		compact = false,
		class: className,
		...rest
	}: {
		/** This page in each language, the current one included, in menu order. */
		languages: readonly LanguageLink[];
		/** The `id` of the language this page is in. */
		current: string;
		/** What the control is, for a screen reader: pass it in the page's language. */
		label?: string;
		/** The side of the button the list lines up with. */
		align?: "start" | "end";
		/** Below 640 px show the icon without the language's name. */
		compact?: boolean;
	} & Omit<HTMLAttributes<HTMLDetailsElement>, "children"> = $props();

	let details = $state<HTMLDetailsElement>();
	const name = $derived(languages.find(({ id }) => id === current)?.label);

	function onkeydown(event: KeyboardEvent) {
		if (event.key !== "Escape" || !details?.open) return;
		const inside = details.contains(document.activeElement);
		details.open = false;
		if (inside) details.querySelector("summary")?.focus();
	}

	function onclick(event: MouseEvent) {
		if (details?.open && !details.contains(event.target as Node)) details.open = false;
	}
</script>

<svelte:window {onkeydown} {onclick} />

{#if languages.length > 1}
	<details bind:this={details} data-slot="language-links" class={cn("group/language relative w-fit shrink-0 text-sm", className)} {...rest}>
		<!-- While open, ::before covers the page, so a press outside closes the list without JavaScript. -->
		<summary
			class="border-input hover:bg-muted focus-visible:border-ring focus-visible:ring-ring/50 dark:bg-input/30 dark:hover:bg-input/50 inline-flex h-8 cursor-pointer list-none items-center gap-1.5 rounded-lg border px-2.5 whitespace-nowrap transition-colors outline-none select-none group-open/language:before:fixed group-open/language:before:inset-0 group-open/language:before:z-40 group-open/language:before:cursor-default focus-visible:ring-3 max-sm:h-11 [&::-webkit-details-marker]:hidden"
		>
			<Languages class="text-muted-foreground size-4 shrink-0" aria-hidden="true" />
			<span class="sr-only">{label ?? kitText("language")}</span>
			<span class={cn(compact && "max-sm:sr-only")} lang={current}>{name}</span>
			<ChevronDown class="text-muted-foreground size-4 shrink-0" aria-hidden="true" />
		</summary>
		<ul
			class={cn(
				"bg-popover text-popover-foreground ring-foreground/10 absolute top-full z-50 mt-1 w-max max-w-[calc(100vw-2rem)] min-w-full list-none rounded-lg p-1 shadow-md ring-1",
				align === "end" ? "end-0" : "start-0",
			)}
		>
			{#each languages as { id, label, href } (id)}
				<li>
					<a
						{href}
						lang={id}
						hreflang={id}
						aria-current={id === current ? "page" : undefined}
						class="hover:bg-[color:var(--menu-highlight,var(--accent))] hover:text-[color:var(--menu-highlight-foreground,var(--accent-foreground))] focus-visible:ring-ring/50 flex items-center justify-between gap-4 rounded-md px-2 py-1.5 outline-none focus-visible:ring-3 max-sm:min-h-11"
						onclick={() => details && (details.open = false)}
					>
						{label}
						{#if id === current}<Check class="size-4 shrink-0" aria-hidden="true" />{/if}
					</a>
				</li>
			{/each}
		</ul>
	</details>
{/if}
