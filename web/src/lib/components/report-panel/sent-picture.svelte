<script lang="ts">
	import ImageOff from "@lucide/svelte/icons/image-off";
	import * as Dialog from "../dialog/index.js";
	import { cn } from "../../utils.js";
	import type { SentPicture } from "./report-list.svelte";

	/** One picture of a sent report: a thumbnail that opens larger, or a line that it is gone. Not exported. */
	let { picture, openLabel, goneText }: { picture: SentPicture; openLabel: string; goneText: string } = $props();

	const TILE = "h-24 w-18 rounded-lg border bg-muted";
	let status = $state<"loading" | "shown" | "gone">("loading");
	let open = $state(false);
</script>

{#if status === "gone"}
	<div data-slot="sent-picture" data-status="gone" class={cn(TILE, "flex flex-col items-center justify-center gap-1 p-1 text-center text-xs text-muted-foreground")}>
		<ImageOff class="size-4 shrink-0" aria-hidden="true" />
		<span class="sr-only">{picture.label}</span>
		<span class="wrap-anywhere">{goneText}</span>
	</div>
{:else}
	<button
		type="button"
		data-slot="sent-picture"
		data-status={status}
		aria-label={openLabel}
		aria-haspopup="dialog"
		aria-busy={status === "loading"}
		class={cn(
			TILE,
			"block cursor-pointer overflow-hidden outline-none focus-visible:ring-3 focus-visible:ring-ring/50",
			status === "loading" && "motion-safe:animate-pulse"
		)}
		onclick={(event) => {
			event.currentTarget.focus(); // Safari does not, and the dialog gives the focus back to it
			open = true;
		}}
	>
		<img
			src={picture.src}
			alt=""
			loading="lazy"
			class={cn("size-full object-contain", status === "loading" && "opacity-0")}
			onload={() => (status = "shown")}
			onerror={() => {
				status = "gone";
				open = false;
			}}
		/>
	</button>
	<Dialog.Root bind:open>
		<Dialog.Content class="max-h-[calc(100dvh-2rem)] w-max sm:max-w-[min(56rem,calc(100vw-2rem))]">
			<Dialog.Header class="pr-10">
				<Dialog.Title class="wrap-anywhere">{picture.label}</Dialog.Title>
			</Dialog.Header>
			<img src={picture.src} alt={picture.label} class="mx-auto max-h-[calc(100dvh-8rem)] max-w-full rounded-lg object-contain" />
		</Dialog.Content>
	</Dialog.Root>
{/if}
