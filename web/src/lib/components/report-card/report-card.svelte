<script lang="ts" module>
	/** `limited`: the person reached the product's limit of reports for now. */
	export type ReportStatus = "draft" | "sending" | "sent" | "failed" | "limited";
</script>

<script lang="ts">
	import { untrack } from "svelte";
	import CircleCheck from "@lucide/svelte/icons/circle-check";
	import MessageSquareWarning from "@lucide/svelte/icons/message-square-warning";
	import X from "@lucide/svelte/icons/x";
	import { Button } from "../button/index.js";
	import * as Card from "../card/index.js";
	import { Input } from "../input/index.js";
	import { Notice } from "../notice/index.js";
	import * as RadioGroup from "../radio-group/index.js";
	import { Textarea } from "../textarea/index.js";
	import { cn } from "../../utils.js";
	import { cleanReport, REPORT_DETAILS_MAX, REPORT_TITLE_MAX, type ReportDraft, type ReportKind, type ReportPicture } from "./draft.js";

	/**
	 * The card on which a person checks, edits and sends a report about the product (Tutored's): a
	 * problem or an idea, a title and details. An assistant may have written the draft; nothing goes
	 * out before Send. Every string is shown as text, and every word is the product's.
	 *
	 * The call to the product's own route stays in the product: `onsend` gets the checked report, and
	 * the product sets `status`. What was typed stays in the card through a failure.
	 *
	 * The product keeps the list of `pictures` too: `onremovepicture` asks it to take one out, and it
	 * sends the ones still in its list.
	 */
	let {
		title,
		level = 3,
		report,
		status = "draft",
		kindLabel,
		defectLabel,
		requirementLabel,
		titleLabel,
		detailsLabel,
		hint,
		reporter,
		sendLabel,
		sendingLabel,
		cancelLabel,
		sentText,
		failedText,
		limitedText,
		pictures = [],
		picturesLabel,
		removePictureLabel,
		onremovepicture,
		onsend,
		oncancel,
		class: className,
	}: {
		title: string;
		level?: 2 | 3;
		/** The draft. Read once: wrap the card in `{#key id}` when another draft can take its place. */
		report: ReportDraft;
		status?: ReportStatus;
		kindLabel: string;
		/** The word for a problem. */
		defectLabel: string;
		/** The word for an idea. */
		requirementLabel: string;
		titleLabel: string;
		detailsLabel: string;
		/** Above the buttons: check it first, no passwords, nothing is sent before Send. */
		hint: string;
		/** Who the report comes from, by role only ("Sent as: learner"), never a name, e-mail or id. */
		reporter?: string;
		sendLabel: string;
		sendingLabel: string;
		cancelLabel: string;
		sentText: string;
		failedText: string;
		limitedText: string;
		onsend: (report: ReportDraft) => void;
		oncancel: () => void;
		class?: string;
	} & (
		| {
				/** At most `REPORT_PICTURES_MAX`; the card shows them all. */
				pictures: ReportPicture[];
				/** Names the row of pictures. */
				picturesLabel: string;
				/** The remove button's name: "Remove Picture 1". */
				removePictureLabel: (picture: ReportPicture) => string;
				/** Take it out of `pictures`. */
				onremovepicture: (id: string) => void;
		  }
		| { pictures?: undefined; picturesLabel?: undefined; removePictureLabel?: undefined; onremovepicture?: undefined }
	) = $props();

	const uid = $props.id();
	const first = untrack(() => cleanReport(report));
	let kind = $state<ReportKind>(first.kind);
	let subject = $state(first.title);
	let details = $state(first.details);

	const clean = $derived(cleanReport({ kind, title: subject, details }));
	const sending = $derived(status === "sending");
	const sent = $derived(status === "sent");
	const problem = $derived(status === "failed" ? failedText : status === "limited" ? limitedText : "");
	const canSend = $derived(!sending && clean.title !== "" && clean.details !== "");

	let heading: HTMLElement;
	let sendButton = $state<HTMLElement | null>(null);
	let pressed = false;
	let pictureList = $state<HTMLElement>();
	/** Where the picture was that the person just removed. */
	let removed = -1;

	function send() {
		if (!canSend) return;
		pressed = true;
		onsend(clean);
	}

	function removePicture(id: string, index: number) {
		removed = index;
		onremovepicture?.(id);
	}

	// The removed picture's button had the focus: give it to the next picture's, else to Send, or to
	// the heading while Send is off.
	$effect(() => {
		void pictures.length; // a new list, or the same one with a picture less
		if (removed < 0) return;
		const index = removed;
		removed = -1;
		const active = document.activeElement;
		if (active && active !== document.body) return;
		const buttons = pictureList?.querySelectorAll<HTMLElement>("[data-report=remove-picture]") ?? [];
		(buttons[Math.min(index, buttons.length - 1)] ?? (canSend ? sendButton : heading))?.focus();
	});

	// A disabled or removed button drops the focus to the page. Once the product has its answer, give
	// it back: to Send when the report did not go, else to the heading. Focus the person moved
	// elsewhere meanwhile is left alone.
	$effect(() => {
		const now = status;
		if (now === "sending" || !pressed) return;
		pressed = false;
		const active = document.activeElement;
		if (!active || active === document.body) (now === "sent" ? heading : sendButton)?.focus();
	});
</script>

<Card.Root size="sm" data-slot="report-card" data-status={status} role="group" aria-labelledby="{uid}-heading" class={cn("w-full", className)}>
	<Card.Header>
		<Card.Title class="flex min-w-0 items-center gap-2">
			{#if sent}<CircleCheck class="size-4 shrink-0 text-success" aria-hidden="true" />{:else}<MessageSquareWarning
					class="size-4 shrink-0 text-muted-foreground"
					aria-hidden="true"
				/>{/if}
			<svelte:element this={level === 2 ? "h2" : "h3"} bind:this={heading} id="{uid}-heading" tabindex="-1" class="min-w-0 wrap-anywhere outline-none"
				>{title}</svelte:element
			>
		</Card.Title>
	</Card.Header>
	<Card.Content class="flex flex-col gap-3">
		{#if sent}
			<p data-slot="report-sent-title" class="font-medium wrap-anywhere">{clean.title}</p>
		{:else}
			<RadioGroup.Root bind:value={kind} disabled={sending} aria-label={kindLabel} class="flex flex-wrap gap-2">
				{#each [["defect", defectLabel], ["requirement", requirementLabel]] as [value, label] (value)}
					<label
						for="{uid}-{value}"
						class={cn(
							"flex min-h-8 min-w-0 items-center gap-2 rounded-lg border px-3 py-1 max-sm:min-h-11",
							kind === value ? "border-primary bg-muted" : "border-input",
							sending ? "cursor-not-allowed" : "cursor-pointer"
						)}
					>
						<RadioGroup.Item {value} id="{uid}-{value}" data-report-kind={value} />
						<span class="min-w-0 wrap-anywhere">{label}</span>
					</label>
				{/each}
			</RadioGroup.Root>
			<div class="flex flex-col gap-1">
				<label for="{uid}-title" class="text-xs text-muted-foreground">{titleLabel}</label>
				<Input
					id="{uid}-title"
					name="report-title"
					class="max-sm:h-11"
					maxlength={REPORT_TITLE_MAX}
					aria-required="true"
					disabled={sending}
					bind:value={subject}
				/>
			</div>
			<div class="flex flex-col gap-1">
				<label for="{uid}-details" class="text-xs text-muted-foreground">{detailsLabel}</label>
				<Textarea
					id="{uid}-details"
					name="report-details"
					class="max-h-80"
					rows={4}
					maxlength={REPORT_DETAILS_MAX}
					aria-required="true"
					disabled={sending}
					bind:value={details}
				/>
			</div>
			{#if pictures.length}
				<ul bind:this={pictureList} data-slot="report-pictures" aria-label={picturesLabel} class="flex flex-wrap gap-2">
					{#each pictures as picture, index (picture.id)}
						<!-- The button is small, so that it covers little of the picture; its press area is 44 px. -->
						<li class="relative">
							<img src={picture.src} alt={picture.label} class="h-36 w-28 rounded-lg border bg-muted object-contain text-xs text-muted-foreground" />
							<Button
								data-report="remove-picture"
								variant="outline"
								size="icon-sm"
								class="absolute top-1 right-1 after:absolute after:-inset-[9px] max-sm:size-7 max-sm:min-h-0 max-sm:min-w-0 dark:bg-background dark:hover:bg-muted"
								disabled={sending}
								aria-label={removePictureLabel?.(picture)}
								title={removePictureLabel?.(picture)}
								onclick={() => removePicture(picture.id, index)}><X /></Button
							>
						</li>
					{/each}
				</ul>
			{/if}
			<div class="flex flex-col gap-1 text-xs text-muted-foreground">
				<p id="{uid}-hint" data-slot="report-hint" class="wrap-anywhere">{hint}</p>
				{#if reporter}<p data-slot="report-reporter" class="wrap-anywhere">{reporter}</p>{/if}
			</div>
			{#if problem}<div id="{uid}-problem"><Notice tone={status === "limited" ? "warning" : "error"} text={problem} /></div>{/if}
			<div class="flex flex-wrap gap-2">
				<Button
					bind:ref={sendButton}
					data-report="send"
					disabled={!canSend}
					aria-busy={sending}
					aria-describedby={problem ? `${uid}-problem ${uid}-hint` : `${uid}-hint`}
					onclick={send}>{sending ? sendingLabel : sendLabel}</Button
				>
				<Button data-report="cancel" variant="outline" disabled={sending} onclick={() => oncancel()}>{cancelLabel}</Button>
			</div>
		{/if}
		<!-- Always there, so a screen reader hears the text arrive. -->
		<p data-slot="report-status" role="status" class="text-sm text-muted-foreground wrap-anywhere empty:sr-only">{sent ? sentText : ""}</p>
	</Card.Content>
</Card.Root>
