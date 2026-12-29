<script lang="ts">
	import { afterNavigate, goto, replaceState } from "$app/navigation";
	import { page } from "$app/state";
	import { onMount, type Snippet } from "svelte";
	import { cn } from "../../utils.js";
	import { isInFrame } from "../app-shell/frame.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import * as NativeSelect from "../native-select/index.js";
	import {
		activeSection,
		idFromHash,
		scrollerOf,
		SECTION_NAV_MIN,
		SECTION_NAV_MIN_IN_TAB,
		toGroups,
		type SectionNavGroup,
		type SectionNavItem,
	} from "./section-nav.js";

	/**
	 * The sections of a long page, around the page's content
	 * (README, "Long pages"). Where the column is 880 px or wider it is a sidebar that stays in view;
	 * below that, one "Jump to" menu that sticks to the top. It marks the section in view, keeps the
	 * address on it without adding steps to Back, and lands on the section a link names, also when
	 * the sections are drawn after data loads. With fewer than five items, or three in a tab, it draws nothing.
	 */
	let {
		sections,
		label,
		stickyTop,
		inTab = false,
		class: className,
		children,
	}: {
		/** The sections the person can see, in the page's order, or groups of them. Each `id` is on its element. */
		sections: readonly SectionNavItem[] | readonly SectionNavGroup[];
		/** The navigation's name, shown over a list without groups. Default "On this page". */
		label?: string;
		/** The height of a header of the product's own that sticks to the top, such as `3rem`. `AppShell`'s is known. */
		stickyTop?: string;
		/** Around the sections of one tab that is longer than a screen: it lists them from three on. */
		inTab?: boolean;
		/** For the content's own layout: `flex flex-col gap-6`. */
		class?: string;
		children: Snippet;
	} = $props();

	const uid = $props.id();
	const inFrame = isInFrame();
	const groups = $derived(toGroups(sections));
	const items = $derived(groups.flatMap((group) => group.items));
	const ids = $derived(items.flatMap((item) => (item.id === undefined ? [] : [item.id])));
	const shown = $derived(items.length >= (inTab ? SECTION_NAV_MIN_IN_TAB : SECTION_NAV_MIN));
	const name = $derived(label ?? kitText("on_this_page"));

	/** The last section jumped to or scrolled into. It may be one that is not in the list yet. */
	let picked = $state("");
	const current = $derived(ids.includes(picked) ? picked : (ids[0] ?? ""));
	const isCurrent = (item: SectionNavItem) =>
		item.id === undefined ? !item.href.includes("#") && new URL(item.href, page.url).pathname === page.url.pathname : item.id === current;
	const valueOf = (item: SectionNavItem) => item.href ?? `#${item.id}`;
	const value = $derived.by(() => {
		const item = items.find(isCurrent);
		return item ? valueOf(item) : "";
	});

	let content: HTMLElement;
	let sidebar = $state<HTMLElement | null>(null);
	let select = $state<HTMLSelectElement | null>(null);
	let jumpWidth = $state(0);
	/**
	 * After a jump, or a link that names a section, that section stays current and in place until the
	 * person moves: a short one near the end never reaches the top, and data that loads above it
	 * would push it away.
	 */
	let held = false;
	/** The page it last landed on. */
	let path = "";

	/** The room the sticky parts take above a section, in px. The content's own scroll margin says it. */
	const margin = () => parseFloat(getComputedStyle(content).scrollMarginTop) || 0;

	function setAddress(id: string) {
		if (idFromHash(location.hash) === id) return;
		// `replaceState` leaves `page.url` as it was, and Back opens the page at what it keeps from there.
		page.url.hash = id;
		replaceState(`#${id}`, page.state);
	}

	function align(behavior: ScrollBehavior) {
		const el = ids.includes(picked) ? document.getElementById(picked) : null;
		if (!el) return;
		el.style.scrollMarginTop = `${margin()}px`;
		el.scrollIntoView({ behavior, block: "start" });
	}

	function jump(id: string) {
		picked = id;
		held = true;
		setAddress(id);
		align(matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth");
	}

	/** The section the scroll is at, "" while none is drawn. */
	function inView(): string {
		const tops = ids.flatMap((id) => {
			const el = document.getElementById(id);
			return el ? [{ id, top: el.getBoundingClientRect().top }] : [];
		});
		const scroller = scrollerOf(content);
		const isPage = scroller === document.scrollingElement;
		const atBottom = scroller.scrollTop > 0 && scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 2;
		const top = isPage ? 0 : scroller.getBoundingClientRect().top;
		return activeSection(tops, top + margin() + 16, atBottom);
	}

	function follow() {
		// In a tab that is hidden but still in the page, every section seems to be at the top.
		if (held || !shown || content.getClientRects().length === 0) return;
		const next = inView();
		if (next && next !== current) {
			picked = next;
			setAddress(next);
		}
	}

	function onLinkClick(event: MouseEvent, id: string) {
		if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return;
		event.preventDefault();
		jump(id);
		focusSection(id);
	}

	/** As the browser's own jump does: the next Tab goes on from the section, not from the list. */
	function focusSection(id: string) {
		const el = document.getElementById(id);
		if (!el) return;
		if (!el.hasAttribute("tabindex")) {
			el.tabIndex = -1;
			el.addEventListener("blur", () => el.removeAttribute("tabindex"), { once: true });
		}
		el.focus({ preventScroll: true });
	}

	function pick(next: string) {
		const item = items.find((it) => valueOf(it) === next);
		if (!item) return;
		if (item.id !== undefined) return jump(item.id);
		// Back to where the person is until the other page opens: the product may ask before leaving.
		if (select) select.value = value;
		void goto(item.href);
	}

	/** Scrolls a sidebar taller than the window just enough to show the current entry. The page and the focus stay. */
	$effect(() => {
		const link = value && sidebar?.querySelector("[aria-current]");
		if (!sidebar || !link) return;
		// The heading over a group's first entry comes along.
		const group = link.closest("[data-group]");
		const from = group?.querySelector("a") === link ? group : link;
		const box = sidebar.getBoundingClientRect();
		const above = from.getBoundingClientRect().top - box.top;
		const below = link.getBoundingClientRect().bottom - box.bottom;
		if (above < 0) sidebar.scrollTop += above;
		else if (below > 0) sidebar.scrollTop += below;
	});

	/** Goes to the section the address names, once it is drawn. */
	function land() {
		path = location.pathname;
		picked = idFromHash(location.hash);
		held = picked !== "";
		align("instant");
	}

	afterNavigate(({ type }) => {
		const id = idFromHash(location.hash);
		// Back and Forward: SvelteKit has put the scroll where it was. Keep that if it is in the section.
		if (type === "popstate" && inView() === id) {
			path = location.pathname;
			picked = id;
			held = false;
			// Another record or another section. A change of the query alone, such as a filter, moves nothing.
		} else if (location.pathname !== path || (id && id !== picked)) land();
	});

	onMount(() => {
		land();
		let frame = 0;
		const onScroll = () => {
			cancelAnimationFrame(frame);
			frame = requestAnimationFrame(follow);
		};
		const release = () => (held = false);
		// Sections drawn or grown after data loads: keep the one the person asked for in place.
		const resize = new ResizeObserver(() => held && align("instant"));
		resize.observe(content);
		// Captured, since a page may scroll inside an element of its own.
		const listen = { capture: true, passive: true } as const;
		window.addEventListener("scroll", onScroll, listen);
		window.addEventListener("hashchange", land);
		const moves = ["wheel", "touchmove", "pointerdown", "keydown"] as const;
		for (const move of moves) window.addEventListener(move, release, listen);
		return () => {
			cancelAnimationFrame(frame);
			resize.disconnect();
			window.removeEventListener("scroll", onScroll, listen);
			window.removeEventListener("hashchange", land);
			for (const move of moves) window.removeEventListener(move, release, listen);
		};
	});
</script>

<!-- 3.5625rem is AppShell's header, which sticks below 640 px. -->
<div
	data-slot="section-nav"
	class={cn("@container/section-nav min-w-0", inFrame && "max-sm:[--section-nav-top:3.5625rem]")}
	style:--section-nav-top={stickyTop}
>
	<div class="flex flex-col gap-4 @min-[880px]/section-nav:flex-row @min-[880px]/section-nav:items-start @min-[880px]/section-nav:gap-8">
		{#if shown}
			<nav
				aria-label={name}
				data-slot="section-nav-menu"
				class="bg-background sticky top-(--section-nav-top,0px) z-20 -mx-4 border-b px-4 py-2 @min-[880px]/section-nav:hidden"
			>
				<div class="relative" style:--jump-width={jumpWidth ? `${jumpWidth}px` : undefined}>
					<label
						for="{uid}-menu"
						bind:offsetWidth={jumpWidth}
						class="text-muted-foreground pointer-events-none absolute inset-y-0 left-0 flex items-center pr-1 pl-2.5 text-base md:text-sm"
						>{kitText("jump_to")}</label
					>
					<NativeSelect.Root
						id="{uid}-menu"
						bind:ref={select}
						bind:value={() => value, pick}
						class="w-full [&_select]:pl-[var(--jump-width,5.5rem)] [&_select]:font-medium [&_select]:text-ellipsis"
					>
						{#each groups as group, i (i)}
							{#if group.heading}
								<NativeSelect.OptGroup label={group.heading}>{@render options(group.items)}</NativeSelect.OptGroup>
							{:else}
								{@render options(group.items)}
							{/if}
						{/each}
					</NativeSelect.Root>
				</div>
			</nav>
			<nav
				bind:this={sidebar}
				aria-label={name}
				data-slot="section-nav-sidebar"
				class="sticky top-[calc(var(--section-nav-top,0px)+1.5rem)] hidden max-h-[calc(100dvh-var(--section-nav-top,0px)-3rem)] w-52 shrink-0 flex-col gap-5 overflow-y-auto @min-[880px]/section-nav:flex"
			>
				{#each groups as group, i (i)}
					{@const heading = group.heading ?? (groups.length === 1 ? name : undefined)}
					<div data-group class="flex flex-col gap-1">
						{#if heading}
							<p id="{uid}-{i}" class="text-muted-foreground px-2.5 text-xs font-semibold tracking-wide wrap-anywhere uppercase">{heading}</p>
						{/if}
						<ul aria-labelledby={heading ? `${uid}-${i}` : undefined} class="flex flex-col gap-0.5">
							{#each group.items as item (valueOf(item))}
								{@const on = isCurrent(item)}
								<li>
									<a
										href={valueOf(item)}
										aria-current={on ? (item.id === undefined ? "page" : "location") : undefined}
										onclick={item.id === undefined ? undefined : (event) => onLinkClick(event, item.id)}
										class={cn(
											"hover:bg-accent hover:text-accent-foreground focus-visible:ring-ring/50 flex min-h-8 items-center rounded-md px-2.5 py-1.5 text-sm wrap-anywhere outline-none focus-visible:ring-2 focus-visible:ring-inset",
											group.heading && "pl-5",
											on ? "bg-accent text-accent-foreground font-semibold" : "text-muted-foreground"
										)}>{item.label}</a
									>
								</li>
							{/each}
						</ul>
					</div>
				{/each}
			</nav>
		{/if}
		<!-- Its scroll margin is the room above a section: under the menu, or level with the sidebar. -->
		<div
			bind:this={content}
			data-slot="section-nav-content"
			class={cn(
				"min-w-0 @min-[880px]/section-nav:flex-1",
				shown
					? "scroll-mt-[calc(var(--section-nav-top,0px)+5rem)] @min-[880px]/section-nav:scroll-mt-[calc(var(--section-nav-top,0px)+1.5rem)]"
					: "scroll-mt-[calc(var(--section-nav-top,0px)+1.5rem)]",
				className
			)}
		>
			{@render children()}
		</div>
	</div>
</div>

{#snippet options(list: readonly SectionNavItem[])}
	{#each list as item (valueOf(item))}<NativeSelect.Option value={valueOf(item)}>{item.label}</NativeSelect.Option>{/each}
{/snippet}
