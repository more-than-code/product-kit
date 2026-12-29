<script lang="ts">
	import X from "@lucide/svelte/icons/x";
	import { tick } from "svelte";
	import { Button } from "../button/index.js";
	import * as Sheet from "../sheet/index.js";
	import { besidePage, phone } from "../../phone.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import Chat, { type ChatProps } from "./chat.svelte";
	import { opensOwnPage } from "./links.js";

	/**
	 * A chat beside the page. From 1024 px it is a panel on the right that the page makes room for, so
	 * both can be used at once; below that it is a drawer over the page, and on a phone the whole
	 * screen. Mount it once, in the root layout: the conversation goes on from page to page.
	 *
	 * A link in it to a page of the product changes the page and leaves the panel open. Where the panel
	 * covers the page it closes, or the person would not see the page; the chat is there when they open it again.
	 */
	let {
		open = $bindable(false),
		title,
		newLabel,
		onnew,
		pages = [],
		intro,
		...chat
	}: ChatProps & {
		open?: boolean;
		/** The panel's title: "Help". */
		title: string;
		/** Default: "New chat". */
		newLabel?: string;
		/** What New chat does. Default: `session.clear()`. */
		onnew?: () => void;
		/** Links under the intro, to pages of the product: "My chats", "Send a report". */
		pages?: readonly { href: string; label: string }[];
	} = $props();

	const beside = $derived(besidePage.current);
	const id = $props.id();
	let panel = $state<HTMLElement | null>(null);
	let opener: HTMLElement | null = null;
	/** `open` for a teardown, where Svelte still reads the old value of a state that has just changed. */
	let shown = false;

	const box = () => panel?.querySelector<HTMLElement>('[data-slot="chat-box"]:not(:disabled)');

	/** On a phone the box would bring up the keyboard over the starters, so the panel itself takes the focus. */
	function focusPanel() {
		((!phone.current && box()) || panel)?.focus();
	}

	function giveBack() {
		if (opener?.isConnected) opener.focus();
		opener = null;
	}

	$effect.pre(() => {
		shown = open;
		if (open) opener ??= document.activeElement instanceof HTMLElement ? document.activeElement : null;
	});

	$effect(() => {
		if (!open || !beside) return;
		void tick().then(focusPanel);
		// On the root element: a drawer's or dialog's scroll lock saves the body's styles and writes them back.
		const { style } = document.documentElement;
		const was = style.paddingRight;
		style.paddingRight = "26rem";
		return () => {
			style.paddingRight = was;
			// Only from the panel: someone already typing on the page stays there.
			if (!shown && (!document.activeElement || document.activeElement === document.body)) giveBack();
			if (!shown) opener = null;
		};
	});

	/** The focus goes with the person to the new page, not back to what opened the panel. */
	function leaveFor(event: MouseEvent) {
		if (!opensOwnPage(event)) return;
		opener = null;
		open = false;
	}

	function startNew() {
		if (onnew) onnew();
		else chat.session.clear();
		focusPanel();
	}
</script>

{#snippet newChat()}
	<Button variant="ghost" size="sm" disabled={chat.session.messages.length === 0} onclick={startNew}>{newLabel ?? kitText("chat_new")}</Button>
{/snippet}

{#snippet start()}
	{#if typeof intro === "string"}<p class="text-muted-foreground text-sm">{intro}</p>{:else}{@render intro?.()}{/if}
	{#if pages.length > 0}
		<p data-slot="chat-pages" class={["flex flex-wrap gap-x-4 text-sm", intro && "-mt-2"]}>
			{#each pages as { href, label } (href)}
				<a {href} class="text-primary inline-flex items-center underline underline-offset-4 max-sm:min-h-11">{label}</a>
			{/each}
		</p>
	{/if}
{/snippet}

{#if beside}
	{#if open}
		<!-- svelte-ignore a11y_no_noninteractive_element_interactions (Escape closes it from anywhere inside) -->
		<aside
			bind:this={panel}
			data-slot="chat-panel"
			aria-labelledby="{id}-title"
			tabindex="-1"
			class="bg-background text-foreground fixed inset-y-0 right-0 z-40 flex w-[26rem] flex-col border-l outline-none"
			onkeydown={(event) => {
				if (event.key === "Escape" && !event.defaultPrevented && !event.isComposing) open = false;
			}}
		>
			<header class="flex items-center gap-1 border-b py-2 pr-2 pl-4">
				<h2 id="{id}-title" class="min-w-0 flex-1 text-base font-medium wrap-anywhere">{title}</h2>
				{@render newChat()}
				<Button variant="ghost" size="icon-sm" aria-label={kitText("close")} onclick={() => (open = false)}><X /></Button>
			</header>
			<Chat {...chat} intro={start} class="flex-1" />
		</aside>
	{/if}
{:else}
	<Sheet.Root bind:open>
		<Sheet.Content
			bind:ref={panel}
			data-chat-panel
			showCloseButton={false}
			class="bg-background gap-0 pt-[env(safe-area-inset-top)] pb-[max(env(safe-area-inset-bottom),var(--keyboard-inset,0px))] outline-none max-sm:w-full! max-sm:border-l-0! data-[side=right]:sm:max-w-md"
			onclick={leaveFor}
			onOpenAutoFocus={(event) => {
				event.preventDefault();
				focusPanel();
			}}
			onCloseAutoFocus={(event) => {
				event.preventDefault();
				// The window can also have grown: then the panel beside the page goes on, and the focus with it.
				if (!shown) giveBack();
			}}
		>
			<header class="flex items-center gap-1 border-b py-2 pr-2 pl-4">
				<Sheet.Title class="min-w-0 flex-1 wrap-anywhere">{title}</Sheet.Title>
				{@render newChat()}
				<Button variant="ghost" size="icon-sm" aria-label={kitText("close")} onclick={() => (open = false)}><X /></Button>
			</header>
			<Chat {...chat} intro={start} class="flex-1" />
		</Sheet.Content>
	</Sheet.Root>
{/if}
