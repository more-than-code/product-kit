<script lang="ts" module>
	/** What a dialog trigger rendered through `trigger` receives. */
	export type RowActionTriggerProps = { class?: string; "aria-label"?: string };
</script>

<script lang="ts">
	import type { Component, Snippet } from "svelte";
	import { Button, buttonVariants } from "../button/index.js";
	import * as Tooltip from "../tooltip/index.js";
	import { cn } from "../../utils.js";

	/**
	 * One icon action in a table row (Deploybot's, plus DD's `href`): an icon button with a tooltip.
	 * `blockedReason` keeps it focusable with `aria-disabled` and says why it cannot run; `trigger`
	 * renders a dialog's trigger with the same look; `type="submit"` submits the row's form. A click
	 * never reaches the row behind it.
	 */
	let {
		label,
		tip,
		icon: Icon,
		destructive = false,
		href,
		type = "button",
		name,
		value,
		trigger,
		disabled = false,
		blockedReason = null,
		id,
		describedBy,
		onclick,
	}: {
		/** The accessible name; the tooltip starts with it. */
		label: string;
		/** A further sentence in the tooltip. */
		tip?: string;
		icon: Component;
		destructive?: boolean;
		/** A link instead of a button. */
		href?: string;
		type?: "button" | "submit";
		name?: string;
		value?: string;
		/** A dialog or alert-dialog trigger; omit for a button, link or form submit. */
		trigger?: Snippet<[RowActionTriggerProps]>;
		disabled?: boolean;
		/** Why the action cannot run now; its description and tooltip. */
		blockedReason?: string | null;
		id?: string;
		/** The id of a visible note that describes the button (a row badge). */
		describedBy?: string;
		onclick?: (event: MouseEvent) => void;
	} = $props();

	function tooltipClass(prop: unknown): string | undefined {
		return typeof prop === "string" ? prop : undefined;
	}

	/** A click stops here, so it never reaches the row; a disabled action only passes it to the tooltip. */
	function run(tooltipClick: unknown, event: MouseEvent, act = true) {
		event.stopPropagation();
		if (typeof tooltipClick === "function") tooltipClick(event);
		if (act) onclick?.(event);
	}

	const reasonId = $props.id();
	const hover = $derived(blockedReason ? `${label}. ${blockedReason}` : tip ? `${label}. ${tip}` : label);
	const tone = $derived(destructive ? "text-destructive" : undefined);
</script>

<Tooltip.Provider>
	<Tooltip.Root>
		<Tooltip.Trigger>
			{#snippet child({ props })}
				{#if disabled}
					<span
						{...props}
						class={cn("inline-flex", tooltipClass(props.class))}
						title={hover}
						onclick={(event: MouseEvent) => run(props.onclick, event, false)}
					>
						<Button type="button" disabled aria-disabled="true" variant="ghost" size="icon-sm" class="pointer-events-none" aria-label={label}>
							<Icon class="size-4" />
						</Button>
					</span>
				{:else if blockedReason}
					<Button
						{...props}
						type="button"
						variant="ghost"
						size="icon-sm"
						class={cn("cursor-not-allowed opacity-50", tooltipClass(props.class))}
						aria-label={label}
						aria-disabled="true"
						aria-describedby={reasonId}
						onclick={(event: MouseEvent) => {
							event.preventDefault();
							event.stopPropagation();
						}}
					>
						<Icon class="size-4" />
					</Button>
				{:else if trigger}
					{@render trigger({
						...props,
						class: cn(buttonVariants({ variant: "ghost", size: "icon-sm" }), tone, tooltipClass(props.class)),
						"aria-label": label,
					} as RowActionTriggerProps)}
				{:else}
					<Button
						{...props}
						id={id ?? (props.id as string | undefined)}
						onclick={(event: MouseEvent) => run(props.onclick, event)}
						{href}
						type={href ? undefined : type}
						{name}
						{value}
						variant="ghost"
						size="icon-sm"
						class={cn(tone, tooltipClass(props.class))}
						aria-label={label}
						aria-describedby={describedBy}
					>
						<Icon class="size-4" />
					</Button>
				{/if}
			{/snippet}
		</Tooltip.Trigger>
		<Tooltip.Content>{hover}</Tooltip.Content>
	</Tooltip.Root>
</Tooltip.Provider>
{#if blockedReason}
	<span id={reasonId} class="sr-only">{blockedReason}</span>
{/if}
