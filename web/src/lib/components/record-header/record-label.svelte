<script lang="ts">
	import type { Snippet } from "svelte";
	import { Badge, type BadgeTone } from "../badge/index.js";
	import * as Popover from "../popover/index.js";
	import { cn } from "../../utils.js";

	/**
	 * One fact in `RecordHeader`'s labels row: a list item holding the kit badge in one of three
	 * forms, chosen by what is passed. Text by default; a link with `href`; with a `popover`
	 * snippet, a button (named by `name`) that opens a kit popover on click, tap, Enter and Space,
	 * and on hover too with `openOnHover`. On a phone (below 768 px) each label row is 32 px and
	 * a link or popover label's hit area is 44 px tall, reaching 6 px into the gaps. A second
	 * child (such as a button beside the chip) goes in `after`, inside the same item; a kit button
	 * there reaches into the gaps the same way, so the row stays 32 px.
	 */
	let {
		label,
		children,
		tone,
		variant = "secondary",
		title,
		href,
		popover,
		name,
		openOnHover = false,
		after,
		class: className,
	}: {
		label?: string;
		children?: Snippet;
		tone?: BadgeTone;
		variant?: "secondary" | "outline";
		/** Hover text on the badge. */
		title?: string;
		href?: string;
		popover?: Snippet;
		/** The popover button's accessible name; without it the button reads its text. */
		name?: string;
		openOnHover?: boolean;
		/** Something that sits beside the chip in the same item, such as a small button. */
		after?: Snippet;
		class?: string;
	} = $props();

	const HIT =
		"group inline-flex items-center rounded-4xl outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 max-md:-my-1.5 max-md:min-h-11";
</script>

{#snippet text()}{#if children}{@render children()}{:else}{label}{/if}{/snippet}

<li data-slot="record-label" class={cn("inline-flex min-w-0 items-center gap-1.5 max-md:min-h-8 max-md:[&>[data-slot=button]]:-my-1.5", className)}>
	{#if popover}
		<Popover.Root>
			<Popover.Trigger {openOnHover} aria-label={name} class={cn(HIT, "cursor-pointer")}>
				<Badge {variant} {tone} {title} class="group-hover:opacity-80">{@render text()}</Badge>
			</Popover.Trigger>
			<Popover.Content align="start" collisionPadding={16} class="w-80 max-w-[calc(100vw-2rem)]">
				{@render popover()}
			</Popover.Content>
		</Popover.Root>
	{:else if href}
		<a {href} class={HIT}>
			<Badge {variant} {tone} {title} class="group-hover:opacity-80">{@render text()}</Badge>
		</a>
	{:else}
		<Badge {variant} {tone} {title}>{@render text()}</Badge>
	{/if}
	{@render after?.()}
</li>
