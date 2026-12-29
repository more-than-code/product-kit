<script lang="ts">
	import ImagePlus from "@lucide/svelte/icons/image-plus";
	import RotateCw from "@lucide/svelte/icons/rotate-cw";
	import X from "@lucide/svelte/icons/x";
	import { Button } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { REPORT_PICTURES_MAX, type ReportPicture } from "./draft.js";

	/** The pictures of a report or an addition, each with a remove button, and the button that picks more. Not exported. */
	let {
		pictures,
		label,
		removeLabel,
		disabled,
		onremove,
		onempty,
		addLabel,
		pasteHint,
		onadd,
	}: {
		pictures: ReportPicture[];
		label?: string;
		removeLabel?: (picture: ReportPicture) => string;
		disabled: boolean;
		onremove?: (id: string) => void;
		/** The last one was removed: put the focus somewhere. */
		onempty: () => void;
		/** Without it there is no button to pick files. */
		addLabel?: string;
		/** Beside that button, for a person with a mouse: "or paste a screenshot". */
		pasteHint?: string;
		onadd?: (files: File[]) => void;
	} = $props();

	let list = $state<HTMLElement>();
	let fileInput = $state<HTMLInputElement>();
	let addButton = $state<HTMLElement | null>(null);
	const failures = $derived(pictures.flatMap((p) => (p.upload?.onretry ? [`${p.label}: ${p.upload.text}`] : [])));
	/** Where the picture was that the person just removed. */
	let removed = -1;

	function remove(id: string, index: number) {
		removed = index;
		onremove?.(id);
	}

	function add(all: File[]) {
		const files = all.slice(0, REPORT_PICTURES_MAX - pictures.length);
		if (files.length) onadd?.(files);
	}

	function pick() {
		const files = [...(fileInput?.files ?? [])];
		if (fileInput) fileInput.value = ""; // the same file can be picked again
		add(files);
	}

	/** A pasted picture goes to the card with the focus in it, or to the only card there is, never away from another text field. */
	function paste(event: ClipboardEvent) {
		const data = event.clipboardData;
		if (!onadd || disabled || !data || !addButton || event.defaultPrevented) return;
		const files = [...data.files].filter((file) => file.type.startsWith("image/"));
		if (!files.length) return;
		const target = event.target instanceof Element ? event.target : null;
		const inField = !!target?.closest("input, textarea, select, [contenteditable]");
		if (!addButton.closest("[data-slot=report-card], [data-slot=report-addition-card]")?.contains(target)) {
			const cards = [...document.querySelectorAll("[data-report=add-pictures]")].filter((button) => !button.closest("[hidden]"));
			if (inField || cards.length !== 1 || cards[0] !== addButton) return;
		}
		// Text copied from a document or a sheet comes with a picture of itself: a field takes the text.
		if (inField && data.types.includes("text/html") && data.getData("text/plain").trim()) return;
		event.preventDefault();
		add(files);
	}

	// The removed picture's button had the focus: give it to the next picture's.
	$effect(() => {
		void pictures.length; // a new list, or the same one with a picture less
		if (removed < 0) return;
		const index = removed;
		removed = -1;
		const active = document.activeElement;
		if (active && active !== document.body) return;
		const buttons = list?.querySelectorAll<HTMLElement>("[data-report=remove-picture]") ?? [];
		if (buttons.length) buttons[Math.min(index, buttons.length - 1)].focus();
		else onempty();
	});
</script>

<svelte:window onpaste={paste} />

{#if onadd}
	<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
		<input bind:this={fileInput} type="file" accept="image/png,image/jpeg,image/webp" multiple hidden onchange={pick} />
		<Button
			bind:ref={addButton}
			data-report="add-pictures"
			variant="outline"
			size="sm"
			disabled={disabled || pictures.length >= REPORT_PICTURES_MAX}
			onclick={() => fileInput?.click()}><ImagePlus />{addLabel}</Button
		>
		{#if pasteHint && pictures.length < REPORT_PICTURES_MAX}<span data-slot="report-paste-hint" class="hidden text-xs text-muted-foreground wrap-anywhere pointer-fine:inline">{pasteHint}</span>{/if}
	</div>
	<!-- Always there, so a screen reader hears that a picture failed. -->
	<p role="status" class="sr-only">{failures.join(" ")}</p>
{/if}
{#if pictures.length}
	<ul bind:this={list} data-slot="report-pictures" aria-label={label} class="flex flex-wrap gap-2">
		{#each pictures as picture, index (picture.id)}
			<!-- The button is small, so that it covers little of the picture; its press area is 44 px. -->
			<li class="relative">
				<img src={picture.src} alt={picture.label} class="h-36 w-28 rounded-lg border bg-muted object-contain text-xs text-muted-foreground" />
				{#if picture.upload}
					{@const upload = picture.upload}
					<div
						data-slot="report-picture-upload"
						data-failed={upload.onretry ? "" : undefined}
						class="absolute inset-x-px bottom-px flex flex-col gap-1 rounded-b-lg bg-background/90 p-1.5 text-xs"
					>
						<span class={cn("wrap-anywhere", upload.onretry && "text-destructive")}>{upload.text}</span>
						{#if upload.onretry}
							<Button data-report="retry-picture" variant="outline" size="sm" {disabled} aria-label="{upload.retryLabel}: {picture.label}" onclick={(event: MouseEvent) => {
									// This button goes: keep the focus on the picture.
									(event.currentTarget as HTMLElement).closest("li")?.querySelector<HTMLElement>("[data-report=remove-picture]")?.focus();
									upload.onretry();
								}}
								><RotateCw />{upload.retryLabel}</Button
							>
						{:else}
							<div
								role="progressbar"
								aria-label={picture.label}
								aria-valuemin={0}
								aria-valuemax={100}
								aria-valuenow={upload.percent}
								class="h-1 overflow-hidden rounded-full bg-muted"
							>
								<div
									class={cn("h-full rounded-full bg-primary", upload.percent === undefined && "w-full motion-safe:animate-pulse")}
									style:width={upload.percent === undefined ? undefined : `${upload.percent}%`}
								></div>
							</div>
						{/if}
					</div>
				{/if}
				<Button
					data-report="remove-picture"
					variant="outline"
					size="icon-sm"
					class="absolute top-1 right-1 after:absolute after:-inset-[9px] max-sm:size-7 max-sm:min-h-0 max-sm:min-w-0 dark:bg-background dark:hover:bg-muted"
					{disabled}
					aria-label={removeLabel?.(picture)}
					title={removeLabel?.(picture)}
					onclick={() => remove(picture.id, index)}><X /></Button
				>
			</li>
		{/each}
	</ul>
{/if}
