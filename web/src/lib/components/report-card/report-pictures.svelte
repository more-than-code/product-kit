<script lang="ts">
	import X from "@lucide/svelte/icons/x";
	import { Button } from "../button/index.js";
	import type { ReportPicture } from "./draft.js";

	/** The pictures of a report or an addition, each with a remove button. Not exported. */
	let {
		pictures,
		label,
		removeLabel,
		disabled,
		onremove,
		onempty,
	}: {
		pictures: ReportPicture[];
		label?: string;
		removeLabel?: (picture: ReportPicture) => string;
		disabled: boolean;
		onremove?: (id: string) => void;
		/** The last one was removed: put the focus somewhere. */
		onempty: () => void;
	} = $props();

	let list = $state<HTMLElement>();
	/** Where the picture was that the person just removed. */
	let removed = -1;

	function remove(id: string, index: number) {
		removed = index;
		onremove?.(id);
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

{#if pictures.length}
	<ul bind:this={list} data-slot="report-pictures" aria-label={label} class="flex flex-wrap gap-2">
		{#each pictures as picture, index (picture.id)}
			<!-- The button is small, so that it covers little of the picture; its press area is 44 px. -->
			<li class="relative">
				<img src={picture.src} alt={picture.label} class="h-36 w-28 rounded-lg border bg-muted object-contain text-xs text-muted-foreground" />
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
