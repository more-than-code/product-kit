<script lang="ts">
	import Ellipsis from "@lucide/svelte/icons/ellipsis";
	import { Button, buttonVariants } from "../button/index.js";
	import * as DropdownMenu from "../dropdown-menu/index.js";
	import { BottomSheet } from "../bottom-sheet/index.js";
	import { phone, SHEET_ROW, SHEET_RULE } from "../../phone.js";
	import { cn } from "../../utils.js";
	import { itemName, linkTarget, menuOnWide, sheetItemLabel, type RowMenuAction, type RowMenuItem } from "./row-menu.js";

	/**
	 * A row's ⋯ menu (Deploybot's behaviour, DD's item shape): a dropdown from 640 px up and the kit's
	 * bottom sheet on phones. A chosen action runs after the menu has closed, so a dialog it opens
	 * keeps focus; `href` items are real links. A click never reaches the row behind it. When every
	 * item is `phoneOnly`, the button shows on phones only.
	 */
	let {
		id,
		label,
		items,
		subject,
		drop,
		disabled = false,
		keepSlot = false,
		class: className,
	}: {
		/** The ⋯ button's id: a dialog opened from the menu returns focus here. Default: a generated one. */
		id?: string;
		/** The ⋯ button's accessible name and tooltip, such as "More actions for web". */
		label: string;
		items: readonly RowMenuItem[];
		/** The row's name: the phone sheet's title. Default: `label`. */
		subject?: string;
		/** Names the phone sheet drops from the end of each item. Default: `subject`. */
		drop?: readonly string[];
		disabled?: boolean;
		/** Keep an empty 28 px slot where the button is hidden, so a row's icon grid stays aligned. */
		keepSlot?: boolean;
		class?: string;
	} = $props();

	const wide = $derived(menuOnWide(items));
	const keys = $derived(items.map((item) => (item === "separator" ? "" : (item.key ?? item.label))).filter(Boolean).join(" "));
	const dropped = $derived(drop && drop.length > 0 ? drop : subject ? [subject] : []);
	const stop = (e: Event) => e.stopPropagation();

	function later(item: RowMenuAction) {
		setTimeout(() => item.onselect?.(), 0);
	}

	let sheetOpen = $state(false);
	let chosen: RowMenuAction | null = null;

	function choose(item: RowMenuAction) {
		if (item.disabledReason != null) return;
		chosen = item;
		sheetOpen = false;
	}

	function closed() {
		const item = chosen;
		chosen = null;
		item?.onselect?.();
	}

	$effect(() => {
		if (!phone.current) sheetOpen = false;
	});
</script>

{#if items.length === 0}
	{#if keepSlot}<span class="size-7" aria-hidden="true" data-empty-slot></span>{/if}
{:else}
	{#if keepSlot && !wide}
		<span class="size-7 max-sm:hidden" aria-hidden="true" data-empty-slot></span>
	{/if}
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<span data-slot="row-menu" class={cn("contents", className)} onclick={stop}>
		{#if phone.current}
			<BottomSheet
				bind:open={sheetOpen}
				title={subject ?? label}
				triggerId={id}
				triggerClass={buttonVariants({ variant: "ghost", size: "icon-sm" })}
				triggerLabel={label}
				triggerProps={{ disabled, "data-row-menu": keys }}
				onCloseComplete={closed}
			>
				{#snippet trigger()}
					<Ellipsis class="size-4" />
				{/snippet}
				{#each items as item, i (i)}
					{#if item === "separator"}
						<div class={SHEET_RULE} role="separator"></div>
					{:else if item.href && item.disabledReason == null}
						<a href={item.href} {...linkTarget(item)} class={cn(SHEET_ROW, item.destructive && "text-destructive")} data-menu-key={item.key ?? item.label} onclick={() => (sheetOpen = false)}>
							<span class="break-words">{sheetItemLabel(item.label, dropped)}</span>
						</a>
					{:else}
						<button
							type="button"
							class={cn(SHEET_ROW, item.destructive && "text-destructive", item.disabledReason != null && "text-muted-foreground")}
							aria-label={itemName(item)}
							aria-disabled={item.disabledReason != null ? "true" : undefined}
							data-menu-key={item.key ?? item.label}
							onclick={() => choose(item)}
						>
							<span class="flex min-w-0 flex-col">
								<span class="break-words">{sheetItemLabel(item.label, dropped)}</span>
								{#if item.disabledReason}<span class="text-sm">{item.disabledReason}</span>{/if}
							</span>
						</button>
					{/if}
				{/each}
			</BottomSheet>
		{:else}
			<DropdownMenu.Root>
				<!-- The id goes to bits-ui, which generates one when it is undefined. Set on the button after
				     its props, an undefined id blanked it, and bits-ui finds outside presses by the trigger's
				     id: an empty one matched every id-less element, so the menu never closed (DD hb2z). -->
				<DropdownMenu.Trigger {id}>
					{#snippet child({ props })}
						<Button {...props} variant="ghost" size="icon-sm" class={cn(!wide && "sm:hidden")} aria-label={label} title={label} {disabled} data-row-menu={keys}>
							<Ellipsis class="size-4" />
						</Button>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Content align="end" class="w-auto min-w-48">
					{#each items as item, i (i)}
						{#if item === "separator"}
							<DropdownMenu.Separator />
						{:else}
							{@const Icon = item.icon}
							<DropdownMenu.Item
								class={cn(item.phoneOnly && "sm:hidden")}
								variant={item.destructive ? "destructive" : "default"}
								disabled={item.disabledReason != null}
								title={item.disabledReason ?? undefined}
								data-menu-key={item.key ?? item.label}
								onSelect={() => later(item)}
							>
								{#snippet child({ props })}
									{#if item.href && item.disabledReason == null}
										<a {...props} href={item.href} {...linkTarget(item)}>{#if Icon}<Icon />{/if}{item.label}</a>
									{:else}
										<div {...props}>{#if Icon}<Icon />{/if}{item.label}{#if item.disabledReason}<span class="sr-only">. {item.disabledReason}</span>{/if}</div>
									{/if}
								{/snippet}
							</DropdownMenu.Item>
						{/if}
					{/each}
				</DropdownMenu.Content>
			</DropdownMenu.Root>
		{/if}
	</span>
{/if}
