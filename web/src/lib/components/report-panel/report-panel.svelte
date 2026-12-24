<script lang="ts" module>
	import type { ComponentProps } from "svelte";
	import type { ReportCard, ReportDraft, ReportPicture, ReportStatus } from "../report-card/index.js";
	import type { ReportListProps } from "./report-list.svelte";

	export type ReportToSend = ReportDraft & {
		/** A UUID made once per report: the same on every try, so that a retry files nothing twice. */
		id: string;
		/** What `upload` returned for each picture, in order. */
		pictures: string[];
	};

	/** The words of `ReportCard`, and what sends the report. */
	export type ReportPanelForm = Pick<
		ComponentProps<typeof ReportCard>,
		| "title"
		| "kindLabel"
		| "defectLabel"
		| "requirementLabel"
		| "titleLabel"
		| "detailsLabel"
		| "hint"
		| "reporter"
		| "sendLabel"
		| "sendingLabel"
		| "cancelLabel"
		| "sentText"
		| "failedText"
		| "limitedText"
	> & {
		/** Posts it and says how that went. A rejection counts as `failed`. */
		onsend: (report: ReportToSend) => Promise<Extract<ReportStatus, "sent" | "failed" | "limited">>;
		/** Without it the form takes no pictures. */
		pictures?: ReportPanelPictures;
	};

	export type ReportPanelPictures = {
		/**
		 * Stores one picture and returns its id. Reject when it failed or was refused. `onprogress` takes
		 * 0 to 100 and is optional to call; `signal` aborts when the person removes the picture.
		 */
		upload: (file: File, options: { signal: AbortSignal; onprogress: (percent: number) => void }) => Promise<string>;
		/** "Add pictures (up to 4)". */
		addLabel: string;
		/** Names the row of pictures. */
		listLabel: string;
		/** "Picture 1", also its alternative text. */
		pictureLabel: (n: number) => string;
		/** The remove button's name: "Remove Picture 1". */
		removeLabel: (picture: ReportPicture) => string;
		uploadingText: string;
		failedText: string;
		retryLabel: string;
	};
</script>

<script lang="ts">
	import { onDestroy } from "svelte";
	import * as Sheet from "../sheet/index.js";
	import * as Tabs from "../tabs/index.js";
	import { ReportCard as Card } from "../report-card/index.js";
	import ReportList from "./report-list.svelte";

	/**
	 * Where a person reports a problem or an idea by hand and sees the ones they sent: a drawer on the
	 * right, the whole screen below 640 px. Mount it once, in the root layout, and open it
	 * from a row in Settings (README, "Report button"). The kit names no route: the product uploads, sends and loads.
	 *
	 * What was typed and its pictures stay while the panel is closed, until Cancel or a sent report.
	 * The next person on the device must not find them: where a sign-out does not load the page again,
	 * remake the panel for each account, with `{#key user?.id}` around it.
	 */
	let {
		open = $bindable(false),
		title,
		formLabel,
		listLabel,
		form,
		list,
	}: {
		open?: boolean;
		/** The panel's title: "Report". */
		title: string;
		/** The tab with the form: "New report". */
		formLabel: string;
		/** The tab with the sent ones: "My reports". */
		listLabel: string;
		form: ReportPanelForm;
		list: Omit<ReportListProps, "level" | "class">;
	} = $props();

	type Picture = { key: string; file: File; src: string; id?: string; percent?: number; failed: boolean; abort: AbortController };
	const EMPTY: ReportDraft = { kind: "defect", title: "", details: "" };

	let tab = $state("form");
	let status = $state<ReportStatus>("draft");
	let pictures = $state<Picture[]>([]);
	/** Which form it is: a new number empties the card. */
	let round = $state(0);
	let made = 0;
	/** What the card holds, for when it is made again. */
	let draft = $state.raw(EMPTY);
	let reportId = "";

	const { onsend: _, pictures: __, ...words } = $derived(form);
	const shown = $derived<ReportPicture[]>(
		pictures.map((p, i) => ({
			id: p.key,
			src: p.src,
			label: form.pictures?.pictureLabel(i + 1) ?? "",
			upload: !form.pictures || p.id !== undefined
				? undefined
				: p.failed
					? { text: form.pictures.failedText, retryLabel: form.pictures.retryLabel, onretry: () => void upload(p.key) }
					: { text: form.pictures.uploadingText, percent: p.percent },
		}))
	);

	/** crypto.randomUUID is missing on plain http, where a self-hosted product may run. */
	function uuid(): string {
		const b = crypto.getRandomValues(new Uint8Array(16));
		b[6] = (b[6] & 0x0f) | 0x40;
		b[8] = (b[8] & 0x3f) | 0x80;
		return [...b].map((x) => x.toString(16).padStart(2, "0")).join("").replace(/^(.{8})(.{4})(.{4})(.{4})/, "$1-$2-$3-$4-");
	}

	function drop(picture: Picture) {
		picture.abort.abort();
		URL.revokeObjectURL(picture.src);
	}

	function reset() {
		pictures.forEach(drop);
		pictures = [];
		draft = EMPTY;
		reportId = "";
		status = "draft";
		round++;
	}

	async function upload(key: string) {
		const picture = pictures.find((p) => p.key === key);
		if (!picture || !form.pictures) return;
		picture.failed = false;
		picture.percent = undefined;
		try {
			picture.id = await form.pictures.upload(picture.file, {
				signal: picture.abort.signal,
				onprogress: (percent) => (picture.percent = Math.min(100, Math.max(0, Math.round(percent)))),
			});
		} catch {
			picture.failed = true;
		}
	}

	function add(files: File[]) {
		for (const file of files) {
			const key = `p${++made}`;
			pictures.push({ key, file, src: URL.createObjectURL(file), failed: false, abort: new AbortController() });
			void upload(key);
		}
	}

	function remove(key: string) {
		const picture = pictures.find((p) => p.key === key);
		if (!picture) return;
		drop(picture);
		pictures = pictures.filter((p) => p.key !== key);
	}

	async function send(report: ReportDraft) {
		status = "sending";
		reportId ||= uuid();
		try {
			status = await form.onsend({ ...report, id: reportId, pictures: pictures.flatMap((p) => p.id ?? []) });
		} catch {
			status = "failed";
		}
	}

	onDestroy(() => pictures.forEach(drop));
</script>

<Sheet.Root
	bind:open
	onOpenChangeComplete={(isOpen) => {
		if (!isOpen && status === "sent") reset();
	}}
>
	<Sheet.Content
		data-report-panel
		class="gap-0 max-sm:w-full! max-sm:border-l-0! pt-[env(safe-area-inset-top)] pb-[max(env(safe-area-inset-bottom),var(--keyboard-inset,0px))] data-[side=right]:sm:max-w-md"
	>
		<Sheet.Header class="pr-16 max-sm:pt-3 max-sm:pb-2">
			<Sheet.Title class="flex items-center wrap-anywhere max-sm:min-h-11">{title}</Sheet.Title>
		</Sheet.Header>
		<Tabs.Root
			bind:value={tab}
			onValueChange={(value) => {
				if (value === "list" && status === "sent") reset();
			}}
			class="min-h-0 flex-1 gap-3"
		>
			<div class="px-4">
				<Tabs.List class="w-full max-sm:h-13!">
					<Tabs.Trigger value="form">{formLabel}</Tabs.Trigger>
					<Tabs.Trigger value="list">{listLabel}</Tabs.Trigger>
				</Tabs.List>
			</div>
			<Tabs.Content value="form" class="min-h-0 overflow-y-auto px-4 pt-1 pb-4">
				{#key round}
					<Card
						{...words}
						report={draft}
						{status}
						pictures={shown}
						picturesLabel={form.pictures?.listLabel ?? ""}
						removePictureLabel={(p) => form.pictures?.removeLabel(p) ?? ""}
						onremovepicture={remove}
						addPicturesLabel={form.pictures?.addLabel}
						onaddpictures={form.pictures && add}
						onedit={(report) => (draft = report)}
						onsend={send}
						oncancel={() => {
							open = false;
							reset();
						}}
						class="gap-3 overflow-visible rounded-none bg-transparent py-0 ring-0 [--card-spacing:0px]!"
					/>
				{/key}
			</Tabs.Content>
			<Tabs.Content value="list" class="min-h-0 overflow-y-auto px-4 pt-1 pb-4">
				<!-- Made anew each time, so it holds what was just sent. -->
				{#if tab === "list"}<ReportList {...list} />{/if}
			</Tabs.Content>
		</Tabs.Root>
	</Sheet.Content>
</Sheet.Root>
