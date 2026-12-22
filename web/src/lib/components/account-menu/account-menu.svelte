<script lang="ts">
	import type { Snippet } from "svelte";
	import Languages from "@lucide/svelte/icons/languages";
	import LogOut from "@lucide/svelte/icons/log-out";
	import * as DropdownMenu from "../dropdown-menu/index.js";
	import { buttonVariants } from "../button/index.js";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { ThemeSwitch, type Theme } from "../theme/index.js";
	import { SHEET_ROW, SHEET_RULE } from "../../phone.js";
	import { cn } from "../../utils.js";
	import { avatarInitial, avatarSrc, type AccountLink } from "./account-menu.js";
	import { LanguageSwitch, type LanguageChoice } from "../i18n/index.js";
	import { createLanguagePick } from "../i18n/language-pick.svelte.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The signed-in person's menu, from Deploybot's console. From 640 px an avatar-and-name button
	 * opens a dropdown; below, an avatar button opens a bottom sheet with the same rows: the links,
	 * the product's `extra` rows, the language, the theme switch and Sign out. The avatar shows the image (https
	 * only) and falls back to the name's initial.
	 */
	let {
		user,
		links = [],
		extra,
		i18n,
		theme,
		onsignout,
		label,
		languageLabel,
		themeLabel,
		signOutLabel,
	}: {
		/** `detail` is a second line (an email, a role, the organization). */
		user: { name: string; detail?: string; avatarUrl?: string | null };
		links?: readonly AccountLink[];
		/**
		 * More rows, rendered in the dropdown (`"menu"`) or the phone's sheet (`"sheet"`): a
		 * setting with its own control, say. Use a `DropdownMenu` item in the menu and `SHEET_ROW` in the sheet.
		 */
		extra?: Snippet<["menu" | "sheet"]>;
		/** The `createI18n` object: shows the language switch, once the product has a second language. */
		i18n?: LanguageChoice;
		/** The `createTheme` object: shows the theme switch. */
		theme?: Theme;
		onsignout: () => void;
		/** The menu's name when the person has none. */
		label?: string;
		languageLabel?: string;
		themeLabel?: string;
		signOutLabel?: string;
	} = $props();

	const accountText = $derived(label ?? kitText("account"));
	const languages = $derived(i18n && i18n.locales.length > 1 ? i18n : undefined);
	const pick = createLanguagePick(() => i18n!);
	const languageText = $derived(languageLabel ?? kitText("language"));
	const themeText = $derived(themeLabel ?? kitText("theme"));
	const signOutText = $derived(signOutLabel ?? kitText("sign_out"));
	let sheetOpen = $state(false);
	// The URL whose image failed to load: that one shows the initial, a new URL is tried again.
	let failedUrl = $state<string | null>(null);
	const src = $derived.by(() => {
		const url = avatarSrc(user.avatarUrl);
		return url === failedUrl ? null : url;
	});
	const name = $derived(user.name.trim() || accountText);
	const triggerName = $derived(kitText("label_value", { label: accountText, value: name }));

	function signOut() {
		sheetOpen = false;
		onsignout();
	}
</script>

{#snippet avatar(size: string)}
	{#if src}
		<img {src} alt="" class={cn(size, "shrink-0 rounded-full")} referrerpolicy="no-referrer" onerror={() => (failedUrl = src)} />
	{:else}
		<span
			aria-hidden="true"
			class={cn(size, "bg-muted text-muted-foreground flex shrink-0 items-center justify-center rounded-full text-xs font-medium")}
			>{avatarInitial(user.name)}</span
		>
	{/if}
{/snippet}

<div class="max-sm:hidden" data-slot="account-menu">
	<DropdownMenu.Root>
		<DropdownMenu.Trigger
			class={cn(buttonVariants({ variant: "ghost", size: "sm" }), "max-w-56 min-w-0 shrink overflow-hidden")}
			aria-label={triggerName}
		>
			{@render avatar("size-6")}
			<span class="min-w-0 truncate">{name}</span>
		</DropdownMenu.Trigger>
		<!-- Without a width the content takes the trigger's (a short name) and clips the rows. -->
		<DropdownMenu.Content align="end" class="w-auto max-w-[calc(100vw-2rem)] min-w-56">
			<div class="flex min-w-0 flex-col px-1.5 py-1 text-sm">
				<span class="truncate font-medium">{name}</span>
				{#if user.detail}<span class="text-muted-foreground truncate text-xs">{user.detail}</span>{/if}
			</div>
			<DropdownMenu.Separator />
			{#each links as link (link.href)}
				{@const Icon = link.icon}
				<DropdownMenu.Item>
					{#snippet child({ props })}
						<a href={link.href} {...props}
							><Icon class="size-4" /><span class="min-w-0 truncate">{link.label}</span>
							{#if link.meta}<span class="text-muted-foreground ml-auto shrink-0 pl-2 font-mono text-xs">{link.meta}</span>{/if}</a
						>
					{/snippet}
				</DropdownMenu.Item>
			{/each}
			{@render extra?.("menu")}
			{#if languages || theme}<DropdownMenu.Separator />{/if}
			{#if languages}
				<!-- A menu takes the arrow keys and Tab for itself, so the choice is a submenu here, not a select. -->
				<DropdownMenu.Sub>
					<DropdownMenu.SubTrigger>
						<Languages class="size-4" /><span>{languageText}</span>
						<span class="text-muted-foreground flex-1 pl-3 text-right" lang={pick.value}>{languages.locales.find(({ id }) => id === pick.value)?.label}</span>
					</DropdownMenu.SubTrigger>
					<DropdownMenu.SubContent>
						<DropdownMenu.RadioGroup bind:value={() => pick.value, pick.choose}>
							{#each languages.locales as { id, label } (id)}
								<DropdownMenu.RadioItem value={id} lang={id}>{label}</DropdownMenu.RadioItem>
							{/each}
						</DropdownMenu.RadioGroup>
						{#if pick.failed}<p role="alert" class="text-destructive max-w-56 px-1.5 py-1 text-xs">{kitText("language_failed")}</p>{/if}
					</DropdownMenu.SubContent>
				</DropdownMenu.Sub>
			{/if}
			{#if theme}
				<div class="flex items-center justify-between gap-3 px-1.5 py-1 text-sm">
					<span>{themeText}</span>
					<ThemeSwitch {theme} />
				</div>
			{/if}
			<DropdownMenu.Separator />
			<DropdownMenu.Item onSelect={signOut}><LogOut class="size-4" />{signOutText}</DropdownMenu.Item>
		</DropdownMenu.Content>
	</DropdownMenu.Root>
</div>

<BottomSheet
	bind:open={sheetOpen}
	title={name}
	triggerClass={cn(buttonVariants({ variant: "ghost", size: "icon" }), "size-11 shrink-0 sm:hidden")}
	triggerLabel={triggerName}
>
	{#snippet trigger()}{@render avatar("size-7")}{/snippet}
	{#snippet lead()}{@render avatar("size-9")}{/snippet}
	{#if user.detail}<p class="text-muted-foreground px-3 pb-2 text-sm [overflow-wrap:anywhere]">{user.detail}</p>{/if}
	{#each links as link (link.href)}
		{@const Icon = link.icon}
		<a href={link.href} class={SHEET_ROW} onclick={() => (sheetOpen = false)}
			><Icon class="size-5 shrink-0" /><span class="min-w-0">{link.label}</span>
			{#if link.meta}<span class="text-muted-foreground ml-auto shrink-0 pl-2 font-mono text-sm">{link.meta}</span>{/if}</a
		>
	{/each}
	{@render extra?.("sheet")}
	{#if (languages || theme) && (links.length > 0 || extra)}<div class={SHEET_RULE}></div>{/if}
	{#if languages}
		<div class="flex min-h-12 items-center justify-between gap-3 px-3">
			<span class="text-base">{languageText}</span>
			<LanguageSwitch i18n={languages} label={languageText} />
		</div>
	{/if}
	{#if theme}
		<div class="flex min-h-12 items-center justify-between gap-3 px-3">
			<span class="text-base">{themeText}</span>
			<ThemeSwitch {theme} />
		</div>
	{/if}
	<div class={SHEET_RULE}></div>
	<button type="button" class={SHEET_ROW} onclick={signOut}><LogOut class="size-5 shrink-0" />{signOutText}</button>
</BottomSheet>
