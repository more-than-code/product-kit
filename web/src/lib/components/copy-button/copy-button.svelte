<script lang="ts">
	import type { Component } from "svelte";
	import Check from "@lucide/svelte/icons/check";
	import Copy from "@lucide/svelte/icons/copy";
	import { Button } from "../button/index.js";
	import * as Tooltip from "../tooltip/index.js";
	import { cn } from "../../utils.js";
	import { copyText } from "./copy-text.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * Copies a value to the clipboard and says so, or says that the copy failed and to copy by hand
	 * (Deploybot's, the only version that reports a failure). A text button by default; `iconOnly`
	 * makes an icon button whose tooltip shows `tip`, else the value, and whose accessible name stays
	 * `label`. Every word is a prop.
	 */
	let {
		value,
		label,
		iconOnly = false,
		tip,
		icon: Icon = Copy,
		copiedLabel,
		failedLabel,
		onResult,
		write,
		id,
		disabled = false,
		class: className,
	}: {
		value: string;
		/** The button's text, or the icon button's accessible name. */
		label: string;
		iconOnly?: boolean;
		/** The icon button's tooltip instead of the value (an env row shows "Copy KEY"). */
		tip?: string;
		icon?: Component;
		copiedLabel?: string;
		failedLabel?: string;
		/** Called after each copy with whether it worked. An icon button's failure is the caller's to show. */
		onResult?: (copied: boolean) => void;
		/** The clipboard write; for tests. */
		write?: (text: string) => Promise<void>;
		id?: string;
		disabled?: boolean;
		class?: string;
	} = $props();

	let result = $state<boolean | null>(null);
	const copiedText = $derived(copiedLabel ?? kitText("copied"));

	function tooltipClass(prop: unknown): string | undefined {
		return typeof prop === "string" ? prop : undefined;
	}

	async function copy() {
		result = await copyText(value, write);
		onResult?.(result);
	}
</script>

{#if iconOnly}
	<span data-slot="copy-button" class="inline-flex flex-col items-start">
		<Tooltip.Provider>
			<Tooltip.Root>
				<Tooltip.Trigger>
					{#snippet child({ props })}
						<Button
							{...props}
							type="button"
							variant="ghost"
							size="icon-sm"
							class={cn("text-muted-foreground", tooltipClass(props.class), className)}
							onclick={copy}
							aria-label={label}
							aria-live="polite"
							{disabled}
						>
							{#if result === true}
								<Check class="size-4" />
								<span class="sr-only">{copiedText}</span>
							{:else}
								<Icon class="size-4" />
							{/if}
						</Button>
					{/snippet}
				</Tooltip.Trigger>
				<Tooltip.Content class={tip ? "max-w-sm" : "max-w-sm font-mono break-all"}>{tip ?? value}</Tooltip.Content>
			</Tooltip.Root>
		</Tooltip.Provider>
	</span>
{:else}
	<Button data-slot="copy-button" type="button" variant="outline" size="sm" {id} {disabled} class={className} onclick={copy} aria-live="polite">
		{#if result === true}
			<Check class="size-4" />{copiedText}
		{:else}
			<Icon class="size-4" />{label}
		{/if}
	</Button>
	{#if result === false}
		<p class="text-muted-foreground text-sm" role="status">{failedLabel ?? kitText("copy_failed_by_hand")}</p>
	{/if}
{/if}
