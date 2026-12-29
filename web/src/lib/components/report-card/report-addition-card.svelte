<script lang="ts" module>
	/**
	 * `limited`: the person reached the product's limit of additions. `closed`: the report takes none
	 * any more, so what was written can only go as a new report, and `sending`, `sent`, `failed` and
	 * `limited` after it are about that new report. `draft` starts over.
	 */
	export type ReportAdditionStatus = "draft" | "sending" | "sent" | "failed" | "limited" | "closed";
</script>

<script lang="ts">
	import { untrack } from "svelte";
	import CircleCheck from "@lucide/svelte/icons/circle-check";
	import MessageSquarePlus from "@lucide/svelte/icons/message-square-plus";
	import { Button } from "../button/index.js";
	import * as Card from "../card/index.js";
	import { Dictation, DictationButton, DictationStatus, type DictationOption } from "../dictation/index.js";
	import { Notice } from "../notice/index.js";
	import { Textarea } from "../textarea/index.js";
	import { cn } from "../../utils.js";
	import { cleanNote, REPORT_NOTE_MAX, type ReportPicture } from "./draft.js";
	import ReportPictures from "./report-pictures.svelte";

	/**
	 * The card on which a person adds a note, pictures or both to a report they sent. As on
	 * `ReportCard`, nothing goes out before Send, every string is shown as text and every word is the
	 * product's; the product posts the addition and sets `status`, and keeps the list of `pictures`.
	 */
	let {
		title,
		level = 3,
		subject,
		note = "",
		status = "draft",
		noteLabel,
		hint,
		sendLabel,
		sendingLabel,
		cancelLabel,
		sentText,
		failedText,
		limitedText,
		closedText,
		newReportLabel,
		pictures = [],
		picturesLabel,
		removePictureLabel,
		onremovepicture,
		addPicturesLabel,
		pastePicturesHint,
		onaddpictures,
		dictation = false,
		onsend,
		onnewreport,
		oncancel,
		class: className,
	}: {
		title: string;
		level?: 2 | 3;
		/** The title of the report it goes to. */
		subject: string;
		/** A draft, such as an assistant's. Read once: wrap the card in `{#key id}` when another can take its place. */
		note?: string;
		status?: ReportAdditionStatus;
		noteLabel: string;
		/** Above the buttons: no passwords, and what a picture shows goes along. */
		hint: string;
		sendLabel: string;
		sendingLabel: string;
		cancelLabel: string;
		sentText: string;
		failedText: string;
		limitedText: string;
		/** The report is closed: offer a new one. */
		closedText: string;
		/** Takes Send's place once closed, and keeps it when the new report failed. */
		newReportLabel: string;
		/** At most `REPORT_PICTURES_MAX`; the card shows them all. */
		pictures?: ReportPicture[];
		/** Names the row of pictures. */
		picturesLabel: string;
		/** The remove button's name: "Remove Picture 1". */
		removePictureLabel: (picture: ReportPicture) => string;
		/** Take it out of `pictures`. */
		onremovepicture: (id: string) => void;
		/**
		 * A microphone in the note, where the browser has speech recognition. Its texts are the kit's own.
		 * The browser's maker may process the sound, so the product's privacy page says so first.
		 */
		dictation?: DictationOption;
		/** The cleaned note, "" when only pictures go. */
		onsend: (note: string) => void;
		/** Send a new report with this note and the pictures, right there, and set `status` as for `onsend`. The note is "" when only pictures go. */
		onnewreport: (note: string) => void;
		oncancel: () => void;
		class?: string;
	} & (
		| {
				/** The button that picks files. */
				addPicturesLabel: string;
				/** Beside it, where there is a mouse: "or paste a screenshot". Pasting works without it too. */
				pastePicturesHint?: string;
				/** Put them in `pictures`. Never more than there is room for; their size and type are the server's to check. */
				onaddpictures: (files: File[]) => void;
		  }
		| { addPicturesLabel?: undefined; pastePicturesHint?: undefined; onaddpictures?: undefined }
	) = $props();

	const uid = $props.id();
	let text = $state(untrack(() => cleanNote(note)));

	let field = $state<HTMLElement | null>(null);
	const mic = new Dictation({
		option: () => dictation,
		read: () => text,
		write: (next) => (text = next),
		element: () => field as HTMLTextAreaElement | null,
		max: REPORT_NOTE_MAX,
	});

	const clean = $derived(cleanNote(text));
	const sending = $derived(status === "sending");
	const sent = $derived(status === "sent");
	const closed = $derived(status === "closed");
	// Kept past `closed`, or a new report that failed would be tried again as an addition.
	let asNew = $state(untrack(() => status === "closed"));
	$effect.pre(() => {
		if (status === "closed") asNew = true;
		else if (status === "draft") asNew = false;
	});
	const problem = $derived(status === "failed" ? failedText : status === "limited" ? limitedText : closed ? closedText : "");
	const canSend = $derived(!sending && !mic.active && (clean !== "" || pictures.length > 0) && !pictures.some((p) => p.upload));

	let heading: HTMLElement;
	let sendButton = $state<HTMLElement | null>(null);
	let pressed = false;

	function send() {
		if (!canSend) return;
		pressed = true;
		if (asNew) onnewreport(clean);
		else onsend(clean);
	}

	// As in ReportCard: the focus that Send lost comes back once the product has its answer.
	$effect(() => {
		const now = status;
		if (now === "sending" || !pressed) return;
		pressed = false;
		const active = document.activeElement;
		if (!active || active === document.body) (now === "sent" ? heading : sendButton)?.focus();
	});
</script>

<Card.Root size="sm" data-slot="report-addition-card" data-status={status} role="group" aria-labelledby="{uid}-heading" class={cn("w-full", className)}>
	<Card.Header>
		<Card.Title class="flex min-w-0 items-center gap-2">
			{#if sent}<CircleCheck class="size-4 shrink-0 text-success" aria-hidden="true" />{:else}<MessageSquarePlus
					class="size-4 shrink-0 text-muted-foreground"
					aria-hidden="true"
				/>{/if}
			<svelte:element this={level === 2 ? "h2" : "h3"} bind:this={heading} id="{uid}-heading" tabindex="-1" class="min-w-0 wrap-anywhere outline-none"
				>{title}</svelte:element
			>
		</Card.Title>
	</Card.Header>
	<Card.Content class="flex flex-col gap-3">
		<p data-slot="report-addition-subject" class="font-medium wrap-anywhere">{subject}</p>
		{#if !sent}
			<div class="flex flex-col gap-1">
				<label for="{uid}-note" class="text-xs text-muted-foreground">{noteLabel}</label>
				<div class="relative">
					<Textarea
						bind:ref={field}
						id="{uid}-note"
						name="report-note"
						class={cn("max-h-80", dictation && "pr-9 max-sm:pr-12", mic.active && "border-destructive ring-destructive/20 focus-visible:border-destructive focus-visible:ring-destructive/20 ring-3")}
						rows={3}
						maxlength={REPORT_NOTE_MAX}
						disabled={sending}
						readonly={mic.active}
						bind:value={text}
					/>
					{#if dictation}<DictationButton dictation={mic} label={noteLabel} disabled={sending} class="absolute right-0.5 bottom-0.5" />{/if}
				</div>
				{#if dictation}<DictationStatus dictation={mic} />{/if}
			</div>
			<ReportPictures
				{pictures}
				label={picturesLabel}
				removeLabel={removePictureLabel}
				disabled={sending}
				onremove={onremovepicture}
				onempty={() => (canSend ? sendButton : heading)?.focus()}
				addLabel={addPicturesLabel}
				pasteHint={pastePicturesHint}
				onadd={onaddpictures}
			/>
			<p id="{uid}-hint" data-slot="report-hint" class="text-xs text-muted-foreground wrap-anywhere">{hint}</p>
			{#if problem}<div id="{uid}-problem"><Notice tone={status === "failed" ? "error" : "warning"} text={problem} /></div>{/if}
			<div class="flex flex-wrap gap-2">
				<Button
					bind:ref={sendButton}
					data-report={asNew ? "new-report" : "send"}
					disabled={!canSend}
					aria-busy={sending}
					aria-describedby={problem ? `${uid}-problem ${uid}-hint` : `${uid}-hint`}
					onclick={send}>{sending ? sendingLabel : asNew ? newReportLabel : sendLabel}</Button
				>
				<Button data-report="cancel" variant="outline" disabled={sending} onclick={() => oncancel()}>{cancelLabel}</Button>
			</div>
		{/if}
		<!-- Always there, so a screen reader hears the text arrive. -->
		<p data-slot="report-status" role="status" class="text-sm text-muted-foreground wrap-anywhere empty:sr-only">{sent ? sentText : ""}</p>
	</Card.Content>
</Card.Root>
