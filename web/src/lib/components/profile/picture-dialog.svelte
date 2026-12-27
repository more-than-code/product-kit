<script lang="ts">
	import { Button } from "../button/index.js";
	import * as Dialog from "../dialog/index.js";
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { PHONE_DIALOG } from "../../phone-dialog.js";
	import { cn } from "../../utils.js";
	import { createAttempt } from "../sign-in/attempt.svelte.js";
	import { ZOOM_MAX, fitCrop, moveCrop, startCrop, type Crop } from "./crop.js";
	import { cutPicture, drawCrop } from "./picture-file.js";
	import { profileErrorText } from "./profile-error.js";

	/** Places the picked picture in the square, and sends it. A refusal shows here and keeps it placed. Not exported. */
	let {
		open = $bindable(false),
		picture,
		onsave,
		onsaved,
		onCloseAutoFocus,
	}: {
		open?: boolean;
		picture: HTMLCanvasElement;
		onsave: (picture: Blob) => Promise<unknown>;
		onsaved: () => void;
		onCloseAutoFocus: (event: Event) => void;
	} = $props();

	const uid = $props.id();
	const attempt = createAttempt();
	/** One press of an arrow key, as a part of the square. */
	const STEP = 0.05;
	const ARROWS: Record<string, [number, number]> = { ArrowLeft: [-STEP, 0], ArrowRight: [STEP, 0], ArrowUp: [0, -STEP], ArrowDown: [0, STEP] };

	// A new picture starts in the middle.
	let crop = $derived<Crop>(startCrop(picture));
	let frame = $state<HTMLCanvasElement | null>(null);

	$effect(() => {
		if (frame) drawCrop(frame, picture, crop);
	});

	/** The fingers on the picture, or the mouse. */
	const pointers = new Map<number, { x: number; y: number }>();

	function hold() {
		const [a, b = a] = pointers.values();
		return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2, apart: Math.hypot(a.x - b.x, a.y - b.y) };
	}

	function pointerdown(event: PointerEvent & { currentTarget: HTMLElement }) {
		if (attempt.busy || pointers.size === 2 || (event.pointerType === "mouse" && event.button !== 0)) return;
		event.currentTarget.setPointerCapture?.(event.pointerId);
		pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });
	}

	function pointermove(event: PointerEvent & { currentTarget: HTMLElement }) {
		if (attempt.busy || !pointers.has(event.pointerId)) return;
		const before = hold();
		pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });
		const after = hold();
		const side = event.currentTarget.clientWidth || 1;
		const moved = moveCrop(picture, crop, (after.x - before.x) / side, (after.y - before.y) / side);
		crop = before.apart > 0 && after.apart > 0 ? fitCrop(picture, { ...moved, zoom: (moved.zoom * after.apart) / before.apart }) : moved;
	}

	function keydown(event: KeyboardEvent) {
		const arrow = ARROWS[event.key];
		if (!arrow || event.altKey || event.ctrlKey || event.metaKey) return;
		event.preventDefault();
		if (!attempt.busy) crop = moveCrop(picture, crop, ...arrow);
	}

	async function save() {
		if (attempt.busy) return;
		const outcome = await attempt.run(async () => onsave(await cutPicture(picture, crop)));
		if (!outcome.ok) return;
		open = false;
		onsaved();
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content
		class={cn("flex flex-col sm:max-w-sm", PHONE_DIALOG)}
		showCloseButton={false}
		escapeKeydownBehavior={attempt.busy ? "ignore" : "close"}
		interactOutsideBehavior={attempt.busy ? "ignore" : "close"}
		{onCloseAutoFocus}
	>
		<Dialog.Header class="shrink-0">
			<Dialog.Title>{kitText("profile_place_title")}</Dialog.Title>
			<Dialog.Description>{kitText("profile_place_hint")}</Dialog.Description>
		</Dialog.Header>
		<!-- Out to the dialog's edges and back in, so a focus ring is not cut off. -->
		<div class="-mx-4 -my-1 flex min-h-0 flex-col gap-3 overflow-y-auto px-4 py-1">
			{#if attempt.error}<Notice tone="error" text={profileErrorText(attempt)} />{/if}
			<!-- An application, so that a screen reader passes the arrow keys on. -->
			<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
			<div
				role="application"
				tabindex="0"
				aria-label={kitText("profile_place_label")}
				data-profile="place"
				class="relative mx-auto aspect-square w-full max-w-[max(8rem,min(18rem,100dvh-25rem))] shrink-0 cursor-grab touch-none overflow-hidden rounded-lg outline-none select-none focus-visible:ring-[3px] focus-visible:ring-ring/50 active:cursor-grabbing"
				onpointerdown={pointerdown}
				onpointermove={pointermove}
				onpointerup={(event) => pointers.delete(event.pointerId)}
				onpointercancel={(event) => pointers.delete(event.pointerId)}
				onkeydown={keydown}
			>
				<canvas bind:this={frame} width="576" height="576" class="block size-full"></canvas>
				<!-- The circle it is shown in. -->
				<div class="pointer-events-none absolute inset-0 rounded-full border shadow-[0_0_0_100vmax] shadow-background/65"></div>
			</div>
			<label for="{uid}-zoom" class="mx-auto flex w-full max-w-72 items-center gap-3 text-sm">
				{kitText("profile_zoom")}
				<input
					id="{uid}-zoom"
					type="range"
					min="1"
					max={ZOOM_MAX}
					step="0.01"
					disabled={attempt.busy}
					class="h-6 min-w-0 flex-1 accent-primary max-sm:h-11"
					bind:value={() => crop.zoom, (zoom) => (crop = fitCrop(picture, { ...crop, zoom }))}
				/>
			</label>
		</div>
		<Dialog.Footer class="shrink-0">
			<Button variant="outline" disabled={attempt.busy} onclick={() => (open = false)}>{kitText("cancel")}</Button>
			<Button data-profile="save-picture" class="aria-disabled:opacity-50" aria-disabled={attempt.busy || undefined} aria-busy={attempt.busy || undefined} onclick={save}>{kitText("profile_picture_save")}</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
