<script lang="ts" module>
	/** `limited`: the person reached the product's limit of reports for now. */
	export type ReportStatus = "draft" | "sending" | "sent" | "failed" | "limited";

	/** Something like it was reported before. The check can be wrong, so it never stops a report. */
	export type ReportMatch = {
		/** "This may already be reported." */
		text: string;
		/** The one line about it that the product's team approved, if there is one. */
		summary?: string;
		/** "Me too": adds this report to the earlier one. */
		joinLabel: string;
		/** Takes the place of `sendLabel`: "Send mine anyway". */
		sendLabel: string;
		/** The checked report, as `onsend` gets it. */
		onjoin: (report: ReportDraft) => void;
	};
</script>

<script lang="ts">
	import { tick, untrack } from "svelte";
	import CircleCheck from "@lucide/svelte/icons/circle-check";
	import MessageSquareWarning from "@lucide/svelte/icons/message-square-warning";
	import { Button } from "../button/index.js";
	import * as Card from "../card/index.js";
	import { Dictation, DictationButton, DictationStatus, type DictationOption } from "../dictation/index.js";
	import { Input } from "../input/index.js";
	import { Notice } from "../notice/index.js";
	import * as RadioGroup from "../radio-group/index.js";
	import { Textarea } from "../textarea/index.js";
	import { cn } from "../../utils.js";
	import { cleanReport, REPORT_DETAILS_MAX, REPORT_TITLE_MAX, type ReportDraft, type ReportKind, type ReportPicture } from "./draft.js";
	import ReportPictures from "./report-pictures.svelte";

	/**
	 * The card on which a person checks, edits and sends a report about the product: a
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
		addPicturesLabel,
		pastePicturesHint,
		onaddpictures,
		onedit,
		match,
		addMore,
		dictation = false,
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
		/** Who the report comes from, by role only ("Sent as: member"), never a name, e-mail or id. */
		reporter?: string;
		sendLabel: string;
		sendingLabel: string;
		cancelLabel: string;
		sentText: string;
		failedText: string;
		limitedText: string;
		/** Shows that it may already be reported, with a button to join that report. */
		match?: ReportMatch;
		/** A button on the sent card, such as "Add more", that opens a `ReportAdditionCard`. */
		addMore?: { label: string; onclick: () => void };
		/**
		 * A microphone in the title and the details, where the browser has speech recognition. Its texts are the kit's own.
		 * The browser's maker may process the sound, so the product's privacy page says so first.
		 */
		dictation?: DictationOption;
		onsend: (report: ReportDraft) => void;
		/** Each edit, cleaned: for a product that keeps the draft while the card is gone. */
		onedit?: (report: ReportDraft) => void;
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
				/** The button that picks files. Goes with `onaddpictures`. */
				addPicturesLabel?: string;
				/** Beside it, where there is a mouse: "or paste a screenshot". Pasting works without it too. */
				pastePicturesHint?: string;
				/** Put them in `pictures`. Never more than there is room for; their size and type are the server's to check. */
				onaddpictures?: (files: File[]) => void;
		  }
		| {
				pictures?: undefined;
				picturesLabel?: undefined;
				removePictureLabel?: undefined;
				onremovepicture?: undefined;
				addPicturesLabel?: undefined;
				pastePicturesHint?: undefined;
				onaddpictures?: undefined;
		  }
	) = $props();

	const uid = $props.id();
	const first = untrack(() => cleanReport(report));
	let kind = $state<ReportKind>(first.kind);
	let subject = $state(first.title);
	let details = $state(first.details);

	let subjectField = $state<HTMLElement | null>(null);
	let detailsField = $state<HTMLElement | null>(null);
	const subjectMic = new Dictation({
		option: () => dictation,
		read: () => subject,
		write: (text) => (subject = text),
		element: () => subjectField as HTMLInputElement | null,
		max: REPORT_TITLE_MAX,
	});
	const detailsMic = new Dictation({
		option: () => dictation,
		read: () => details,
		write: (text) => (details = text),
		element: () => detailsField as HTMLTextAreaElement | null,
		max: REPORT_DETAILS_MAX,
	});

	const clean = $derived(cleanReport({ kind, title: subject, details }));
	const sending = $derived(status === "sending");
	const sent = $derived(status === "sent");
	const problem = $derived(status === "failed" ? failedText : status === "limited" ? limitedText : "");
	const describedBy = $derived([problem && `${uid}-problem`, match && `${uid}-match`, `${uid}-hint`].filter(Boolean).join(" "));
	const canSend = $derived(!sending && !subjectMic.active && !detailsMic.active && clean.title !== "" && clean.details !== "" && !pictures.some((p) => p.upload));

	let heading: HTMLElement;
	let sendButton = $state<HTMLElement | null>(null);
	let joinButton = $state<HTMLElement | null>(null);
	let pressed = false;
	/** The last press was on the match's button. */
	let joining = $state(false);

	function send(join: boolean) {
		if (!canSend) return;
		pressed = true;
		joining = join;
		if (join) match?.onjoin(clean);
		else onsend(clean);
	}

	$effect(() => {
		const next = clean;
		untrack(() => onedit?.(next));
	});

	// A disabled or removed button drops the focus to the page. Once the product has its answer, give
	// it back: to the button when the report did not go, else to the heading. Focus the person moved
	// elsewhere meanwhile is left alone.
	$effect(() => {
		const now = status;
		if (now === "sending" || !pressed) return;
		pressed = false;
		const active = document.activeElement;
		if (!active || active === document.body) (now === "sent" ? heading : ((joining && joinButton) || sendButton))?.focus();
	});

	// The same when the product takes the match away while the focus is on its button.
	$effect.pre(() => {
		if (match || !joinButton || document.activeElement !== joinButton) return;
		void tick().then(() => {
			if (document.activeElement === document.body) sendButton?.focus();
		});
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
				<div class="relative">
					<Input
						bind:ref={subjectField}
						id="{uid}-title"
						name="report-title"
						class={cn("max-sm:h-11", dictation && "pr-9 max-sm:pr-12", subjectMic.active && "border-destructive ring-destructive/20 focus-visible:border-destructive focus-visible:ring-destructive/20 ring-3")}
						maxlength={REPORT_TITLE_MAX}
						aria-required="true"
						disabled={sending}
						readonly={subjectMic.active}
						bind:value={subject}
					/>
					{#if dictation}<DictationButton dictation={subjectMic} label={titleLabel} disabled={sending} class="absolute top-1/2 right-0.5 -translate-y-1/2 max-sm:right-0" />{/if}
				</div>
				{#if dictation}<DictationStatus dictation={subjectMic} />{/if}
			</div>
			<div class="flex flex-col gap-1">
				<label for="{uid}-details" class="text-xs text-muted-foreground">{detailsLabel}</label>
				<div class="relative">
					<Textarea
						bind:ref={detailsField}
						id="{uid}-details"
						name="report-details"
						class={cn("max-h-80", dictation && "pr-9 max-sm:pr-12", detailsMic.active && "border-destructive ring-destructive/20 focus-visible:border-destructive focus-visible:ring-destructive/20 ring-3")}
						rows={4}
						maxlength={REPORT_DETAILS_MAX}
						aria-required="true"
						disabled={sending}
						readonly={detailsMic.active}
						bind:value={details}
					/>
					{#if dictation}<DictationButton dictation={detailsMic} label={detailsLabel} disabled={sending} class="absolute right-0.5 bottom-0.5" />{/if}
				</div>
				{#if dictation}<DictationStatus dictation={detailsMic} />{/if}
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
			<div class="flex flex-col gap-1 text-xs text-muted-foreground">
				<p id="{uid}-hint" data-slot="report-hint" class="wrap-anywhere">{hint}</p>
				{#if reporter}<p data-slot="report-reporter" class="wrap-anywhere">{reporter}</p>{/if}
			</div>
			{#if match}
				<div id="{uid}-match">
					<Notice>
						<!-- A notice keeps line breaks, and would show the ones between these lines. -->
						<div class="whitespace-normal">
							<p>{match.text}</p>
							{#if match.summary}<p data-slot="report-match-summary" class="font-medium wrap-anywhere">{match.summary}</p>{/if}
						</div>
					</Notice>
				</div>
			{/if}
			{#if problem}<div id="{uid}-problem"><Notice tone={status === "limited" ? "warning" : "error"} text={problem} /></div>{/if}
			<div class="flex flex-wrap gap-2">
				{#if match}
					<Button
						bind:ref={joinButton}
						data-report="join"
						disabled={!canSend}
						aria-busy={sending && joining}
						aria-describedby={describedBy}
						onclick={() => send(true)}>{sending && joining ? sendingLabel : match.joinLabel}</Button
					>
				{/if}
				<Button
					bind:ref={sendButton}
					data-report="send"
					variant={match ? "outline" : "default"}
					disabled={!canSend}
					aria-busy={sending && !(match && joining)}
					aria-describedby={describedBy}
					onclick={() => send(false)}>{sending && !(match && joining) ? sendingLabel : match ? match.sendLabel : sendLabel}</Button
				>
				<Button data-report="cancel" variant="outline" disabled={sending} onclick={() => oncancel()}>{cancelLabel}</Button>
			</div>
		{/if}
		<!-- Always there, so a screen reader hears the text arrive. -->
		<p data-slot="report-status" role="status" class="text-sm text-muted-foreground wrap-anywhere empty:sr-only">{sent ? sentText : ""}</p>
		{#if sent && addMore}
			<div><Button data-report="add-more" variant="outline" size="sm" onclick={() => addMore.onclick()}>{addMore.label}</Button></div>
		{/if}
	</Card.Content>
</Card.Root>
