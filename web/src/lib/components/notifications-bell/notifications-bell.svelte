<script lang="ts">
	import type { Snippet } from "svelte";
	import { tick } from "svelte";
	import Bell from "@lucide/svelte/icons/bell";
	import * as Popover from "../popover/index.js";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { Button, buttonVariants } from "../button/index.js";
	import { phone } from "../../phone.js";
	import { cn } from "../../utils.js";
	import { bellLabel, type BellRow } from "./label.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * The header bell: a trigger with a dot, and the product's notifications in a popover (640 px and
	 * wider) or the kit's bottom sheet (below). View only: no fetch, no timer, no storage. The product
	 * builds the rows, keeps read state, marks rows read and reads the list again. Lifted from
	 * Deploybot's console (`NotificationsBell`, `NotificationsList`), with DD's popover collision
	 * padding and screen-reader prefix for an urgent row (Product Kit fn94).
	 */
	let {
		rows,
		open = $bindable(false),
		onOpenChange,
		unread,
		loadError,
		markError,
		onopen,
		onmarkall,
		marking = false,
		icon,
		footer: footerSnippet,
		title,
		markAllLabel,
		emptyText,
		loadingText,
		unreadPrefix,
		urgentPrefix,
		label = bellLabel,
		class: className,
	}: {
		/** Null until a list has loaded: "Loading…" shows (unless `loadError` is set). */
		rows: BellRow[] | null;
		open?: boolean;
		/** The bell opened or closed, by the person or by a row click. */
		onOpenChange?: (open: boolean) => void;
		/** The unread count for the trigger's name and dot; default is the unread rows. */
		unread?: number;
		/** The latest read failed: shown above the last list that loaded, if any. */
		loadError?: string;
		/** Marking read failed. */
		markError?: string;
		/** A plain left click on a row: the kit prevents the default and closes the bell first. Without it the row is a plain link. */
		onopen?: (row: BellRow) => void;
		/** Shows "Mark all read" while there are rows. */
		onmarkall?: () => void | Promise<void>;
		/** Mark all read is running: its button is disabled. */
		marking?: boolean;
		/** The row's icon, by the product's kind. */
		icon?: Snippet<[BellRow]>;
		/** Under the list: a What's new link, a desktop switch. */
		footer?: Snippet<["popover" | "sheet"]>;
		title?: string;
		markAllLabel?: string;
		emptyText?: string;
		loadingText?: string;
		unreadPrefix?: string;
		urgentPrefix?: string;
		/** The trigger's accessible name from the unread and urgent counts. */
		label?: (unread: number, urgent: number) => string;
		/** On the trigger. */
		class?: string;
	} = $props();

	const titleId = $props.id();
	const titleText = $derived(title ?? kitText("notifications"));
	let titleEl = $state<HTMLElement | null>(null);

	const unreadCount = $derived(unread ?? rows?.filter((row) => row.unread).length ?? 0);
	const urgentCount = $derived(rows?.filter((row) => row.unread && row.urgent).length ?? 0);
	const canMarkAll = $derived(!marking && unreadCount > 0);

	function setOpen(next: boolean): void {
		open = next;
		onOpenChange?.(next);
	}

	function rowClick(event: MouseEvent, row: BellRow): void {
		if (onopen) {
			if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return;
			event.preventDefault();
			setOpen(false);
			onopen(row);
			return;
		}
		if (event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey) setOpen(false);
	}

	/**
	 * Keep focus inside the bell after Mark all read. While `marking` disables the button, a browser
	 * drops its focus to the page (or the popover moves it to its own container). Afterwards focus goes
	 * back to the button when it is enabled again (a failed mark, new unread rows), else to the title.
	 * Focus the person moved elsewhere is left alone. A failure is the product's to show
	 * (`markError`), so a rejected `onmarkall` is not rethrown.
	 */
	async function markAll(button: HTMLElement): Promise<void> {
		try {
			await onmarkall?.();
		} catch {
			// The product reports it through markError.
		}
		await tick();
		const active = document.activeElement;
		const lost = !active || active === button || active === document.body || active.contains(button);
		if (!lost) return;
		if (button.isConnected && !button.matches(":disabled")) button.focus();
		else titleEl?.focus();
	}
</script>

{#snippet dot()}
	{#if unreadCount > 0}
		<span
			aria-hidden="true"
			data-bell-dot={urgentCount > 0 ? "urgent" : "unread"}
			class={cn("absolute top-1.5 right-1.5 size-2 rounded-full", urgentCount > 0 ? "bg-destructive" : "bg-primary")}
		></span>
	{/if}
{/snippet}

{#snippet markAllButton()}
	{#if onmarkall && (rows?.length ?? 0) > 0}
		<Button
			variant="link"
			size="sm"
			class="h-auto px-0"
			data-bell-mark-all
			disabled={!canMarkAll}
			onclick={(event) => void markAll(event.currentTarget)}>{markAllLabel ?? kitText("mark_all_read")}</Button
		>
	{/if}
{/snippet}

{#snippet list(roomy: boolean)}
	{#if markError}
		<p data-mark-error class="text-destructive px-1 text-sm">{markError}</p>
	{/if}
	{#if loadError}
		<p data-load-error class="text-muted-foreground px-1 py-2 text-sm">{loadError}</p>
	{/if}
	{#if rows == null}
		{#if !loadError}<p data-bell-loading class="text-muted-foreground px-1 py-2 text-sm">{loadingText ?? kitText("loading")}</p>{/if}
	{:else if rows.length === 0}
		<p data-bell-empty class="text-muted-foreground px-1 py-2 text-sm">{emptyText ?? kitText("nothing_new")}</p>
	{:else}
		<ul class={roomy ? "flex flex-col" : "-mx-1 flex max-h-96 flex-col overflow-y-auto"}>
			{#each rows as row (row.key)}
				{@const urgent = row.urgent ?? false}
				<li>
					<a
						href={row.href}
						data-notification={row.key}
						data-read={row.unread ? "false" : "true"}
						data-urgent={urgent ? "true" : undefined}
						class={cn(
							"hover:bg-muted focus-visible:outline-ring flex min-w-0 items-start gap-2 rounded-md px-2 py-2 focus-visible:outline-2",
							roomy && "min-h-14 gap-3 py-3",
							row.unread ? "text-foreground" : "text-muted-foreground"
						)}
						onclick={(event) => rowClick(event, row)}
					>
						<span
							aria-hidden="true"
							data-row-dot
							class={cn("mt-1.5 size-2 shrink-0 rounded-full", row.unread ? (urgent ? "bg-destructive" : "bg-primary") : "")}
						></span>
						{#if icon}
							<span aria-hidden="true" class={cn("mt-0.5 flex shrink-0 [&_svg]:size-4", urgent && "text-destructive")}>
								{@render icon(row)}
							</span>
						{/if}
						<span class="flex min-w-0 flex-col">
							<span class={cn(roomy ? "line-clamp-2 text-base" : "truncate text-sm", row.unread && "font-medium")} title={row.title}>
								{#if row.unread}<span class="sr-only">{unreadPrefix ?? kitText("unread_prefix")}</span>{/if}
								{#if urgent}<span class="sr-only">{urgentPrefix ?? kitText("needs_action_prefix")}</span>{/if}
								{row.title}
							</span>
							{#if row.detail || row.time}
								<span
									class={roomy
										? "text-muted-foreground min-w-0 text-sm [&>[aria-hidden]]:hidden"
										: "text-muted-foreground flex min-w-0 gap-1 text-xs"}
								>
									{#if row.detail}
										<span class={roomy ? "line-clamp-2" : "truncate"} title={row.detail}>{row.detail}</span>
										{#if row.time}<span aria-hidden="true">·</span>{/if}
									{/if}
									{#if row.time}
										<time datetime={row.at} title={row.timeTitle} class="shrink-0">{row.time}</time>
									{/if}
								</span>
							{/if}
						</span>
					</a>
				</li>
			{/each}
		</ul>
	{/if}
{/snippet}

{#if phone.current}
	<BottomSheet
		bind:open
		title={titleText}
		{titleId}
		bind:titleRef={titleEl}
		triggerClass={cn(buttonVariants({ variant: "ghost", size: "icon" }), "relative size-11 shrink-0", className)}
		triggerLabel={label(unreadCount, urgentCount)}
		triggerProps={{ "data-slot": "notifications-bell" }}
		{onOpenChange}
		actions={markAllButton}
	>
		{#snippet trigger()}
			<Bell class="size-5" />
			{@render dot()}
		{/snippet}
		{@render list(true)}
		{#snippet footer()}
			{#if footerSnippet}
				<div data-bell-footer class="mx-4 flex flex-col border-t">{@render footerSnippet("sheet")}</div>
			{/if}
		{/snippet}
	</BottomSheet>
{:else}
	<Popover.Root bind:open {onOpenChange}>
		<Popover.Trigger
			data-slot="notifications-bell"
			class={cn(buttonVariants({ variant: "ghost", size: "icon" }), "relative shrink-0 max-sm:size-11", className)}
			aria-label={label(unreadCount, urgentCount)}
		>
			<Bell class="size-4" />
			{@render dot()}
		</Popover.Trigger>
		<Popover.Content align="end" collisionPadding={16} class="w-80 max-w-[calc(100vw-2rem)]" aria-labelledby={titleId}>
			<div class="flex items-center justify-between gap-2">
				<Popover.Title id={titleId} tabindex={-1} bind:ref={titleEl}>{titleText}</Popover.Title>
				{@render markAllButton()}
			</div>
			{@render list(false)}
			{#if footerSnippet}
				<div data-bell-footer class="flex flex-col gap-2 border-t pt-2">{@render footerSnippet("popover")}</div>
			{/if}
		</Popover.Content>
	</Popover.Root>
{/if}
