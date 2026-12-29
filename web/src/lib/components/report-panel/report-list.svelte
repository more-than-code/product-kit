<script lang="ts" module>
	import type { Snippet } from "svelte";
	import type { ReportKind, ReportPicture } from "../report-card/index.js";

	/** `src` is the product's own address, `label` its alternative text, such as "Picture 1". */
	export type SentPicture = Omit<ReportPicture, "upload">;
	/** What the person added to a report later. */
	export type SentAddition = {
		/** "" when only pictures were added. */
		note: string;
		/** ISO 8601. */
		createdAt: string;
		/** How many pictures went with it. */
		pictures?: number;
		/**
		 * Those of them that the product can show, under the note. Shown only when the list has the words
		 * for them, its `pictures`.
		 */
		pictureList?: SentPicture[];
	};
	/** A report the person sent, as the product stored it. */
	export type SentReport = {
		id: string | number;
		kind: ReportKind;
		title: string;
		details: string;
		/** ISO 8601. */
		createdAt: string;
		/** Those that went with it. Shown only when the list has the words for them, its `pictures`. */
		pictures?: SentPicture[];
		/** Oldest first. Shown only when the list has the words for them, its `additions`. */
		additions?: SentAddition[];
	};
	export type SentReportPage = { reports: SentReport[]; hasMore: boolean };

	export type ReportListProps = {
		/**
		 * One page of the person's own reports, newest first: the first page, or the one after `last`,
		 * the oldest report shown. Reject when it failed.
		 */
		load: (last?: SentReport) => Promise<SentReportPage>;
		/** The date in the person's own format. */
		formatDate: (iso: string) => string;
		/** The words for a problem and an idea. */
		defectLabel: string;
		requirementLabel: string;
		loadingText: string;
		emptyText: string;
		failedText: string;
		retryLabel: string;
		/** "Show older reports". */
		olderLabel: string;
		/** Shows each report's pictures, and those of its `additions`, small, and larger on a press. */
		pictures?: {
			/** Names the row of pictures. */
			listLabel: string;
			/** The thumbnail's name: "Open Picture 1". */
			openLabel: (picture: SentPicture) => string;
			/** In place of one that does not load: "No longer available". */
			goneText: string;
		};
		/** Shows what was added to each report later, under its text. */
		additions?: {
			/** Names the list: "Added later". */
			listLabel: string;
			/** Above each one, with its date from `formatDate`: "Added on 3 May". */
			addedLabel: (date: string) => string;
			/** How many pictures went with it: "2 pictures". */
			picturesLabel: (count: number) => string;
		};
		/**
		 * In each open report, under its text: its state and its actions, such as "Add more" or "Delete".
		 * It is made when the person first opens the report and stays while the report is folded, so an
		 * open form keeps what was typed. `reload` starts the list again from the first page.
		 */
		actions?: Snippet<[report: SentReport, reload: () => Promise<void>]>;
		/** Of each report's title. */
		level?: 2 | 3;
		class?: string;
	};
</script>

<script lang="ts">
	import { onMount, tick } from "svelte";
	import LoaderCircle from "@lucide/svelte/icons/loader-circle";
	import { Button } from "../button/index.js";
	import { Notice } from "../notice/index.js";
	import { EmptyState, ErrorState, LoadingState } from "../state/index.js";
	import { cn } from "../../utils.js";
	import ReportRow from "./report-row.svelte";

	/**
	 * The reports a person sent, newest first, in the `ReportPanel` or on a page of its own. Each is one
	 * row, which opens in place; several can be open. It loads its first page when it appears. Every string
	 * is shown as text and every word is the product's.
	 */
	let {
		load,
		formatDate,
		defectLabel,
		requirementLabel,
		loadingText,
		emptyText,
		failedText,
		retryLabel,
		olderLabel,
		pictures,
		additions,
		actions,
		level = 3,
		class: className,
	}: ReportListProps = $props();

	let reports = $state<SentReport[]>([]);
	let hasMore = $state(false);
	let phase = $state<"loading" | "ready" | "failed">("loading");
	let older = $state<"idle" | "loading" | "failed">("idle");

	let root: HTMLElement;
	let list = $state<HTMLElement>();
	/** Only the latest load may change the list. */
	let run = 0;

	async function first(): Promise<boolean> {
		const mine = ++run;
		older = "loading"; // no older page until this one is in: it would drop the answer
		const page = await attempt();
		if (mine !== run) return false;
		older = "idle";
		phase = page ? "ready" : "failed";
		reports = page?.reports ?? [];
		hasMore = page?.hasMore ?? false;
		return true;
	}

	async function reload() {
		// "Try again", or an action on a report, goes away with the focus on it.
		const focused = root.contains(document.activeElement);
		if (!(await first())) return;
		await tick();
		if (focused && !root?.contains(document.activeElement)) root?.focus();
	}

	async function showOlder() {
		if (older === "loading") return;
		const mine = ++run;
		older = "loading";
		const page = await attempt(reports.at(-1));
		if (mine !== run) return;
		older = page ? "idle" : "failed";
		if (!page) return;
		const known = new Set(reports.map((r) => r.id));
		const first = reports.length;
		reports = [...reports, ...page.reports.filter((r) => !known.has(r.id))];
		hasMore = page.hasMore;
		await tick();
		list?.children[first]?.querySelector("button")?.focus();
	}

	async function attempt(last?: SentReport): Promise<SentReportPage | null> {
		try {
			return await load(last && $state.snapshot(last));
		} catch {
			return null; // what failed is the product's to log
		}
	}

	onMount(() => {
		void first();
		return () => void run++;
	});
</script>

<div bind:this={root} data-slot="report-list" data-status={phase} tabindex="-1" class={cn("@container/report-list flex w-full min-w-0 flex-col gap-3 outline-none", className)}>
	{#if phase === "loading"}
		<LoadingState label={loadingText} />
	{:else if phase === "failed"}
		<ErrorState message={failedText} {retryLabel} onretry={reload} />
	{:else if reports.length === 0}
		<EmptyState title={emptyText} />
	{:else}
		<!-- Clipped, so a row's background keeps to the rounded corners. -->
		<ul bind:this={list} class="divide-y overflow-hidden rounded-xl border bg-card text-card-foreground">
			{#each reports as report (report.id)}
				{#snippet own()}{@render actions?.(report, reload)}{/snippet}
				<ReportRow
					{report}
					kindLabel={report.kind === "requirement" ? requirementLabel : defectLabel}
					date={formatDate(report.createdAt)}
					{level}
					{pictures}
					{additions}
					{formatDate}
					actions={actions && own}
				/>
			{/each}
		</ul>
		{#if older === "failed"}<Notice tone="error" text={failedText} />{/if}
		{#if hasMore}
			<!-- Not disabled while it loads, so it keeps the focus. -->
			<Button data-report="older" variant="outline" class="self-start" aria-busy={older === "loading"} onclick={showOlder}
				>{#if older === "loading"}<LoaderCircle class="animate-spin" aria-hidden="true" />{/if}{olderLabel}</Button
			>
		{/if}
	{/if}
</div>
