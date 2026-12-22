<script lang="ts" module>
	import type { Snippet } from "svelte";
	import type { ReportKind, ReportPicture } from "../report-card/index.js";

	/** `src` is the product's own address, `label` its alternative text, such as "Picture 1". */
	export type SentPicture = Omit<ReportPicture, "upload">;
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
		/** Shows each report's pictures, small, and larger on a press. */
		pictures?: {
			/** Names the row of pictures. */
			listLabel: string;
			/** The thumbnail's name: "Open Picture 1". */
			openLabel: (picture: SentPicture) => string;
			/** In place of one that does not load: "No longer available". */
			goneText: string;
		};
		/**
		 * Under each report: its state and its actions, such as "Add more" or "Delete". `reload` starts
		 * the list again from the first page.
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
	import SentPictureTile from "./sent-picture.svelte";

	/**
	 * The reports a person sent, newest first, in the `ReportPanel` or on a page of its own. It loads
	 * its first page when it appears. Every string is shown as text and every word is the product's.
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
		(list?.children[first] as HTMLElement | undefined)?.focus();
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

<div bind:this={root} data-slot="report-list" data-status={phase} tabindex="-1" class={cn("flex min-w-0 flex-col gap-3 outline-none", className)}>
	{#if phase === "loading"}
		<LoadingState label={loadingText} />
	{:else if phase === "failed"}
		<ErrorState message={failedText} {retryLabel} onretry={reload} />
	{:else if reports.length === 0}
		<EmptyState title={emptyText} />
	{:else}
		<ul bind:this={list} class="flex flex-col gap-3">
			{#each reports as report (report.id)}
				<li tabindex="-1" data-report-id={report.id} class="min-w-0 rounded-xl border bg-card p-4 text-card-foreground outline-none">
					<p class="text-xs text-muted-foreground">
						{report.kind === "requirement" ? requirementLabel : defectLabel} · <time datetime={report.createdAt}>{formatDate(report.createdAt)}</time>
					</p>
					<svelte:element this={level === 2 ? "h2" : "h3"} class="mt-1 text-sm font-medium wrap-anywhere">{report.title}</svelte:element>
					{#if report.details}<p class="mt-2 text-sm wrap-anywhere whitespace-pre-wrap text-muted-foreground">{report.details}</p>{/if}
					{#if pictures && report.pictures?.length}
						<ul data-slot="sent-pictures" aria-label={pictures.listLabel} class="mt-3 flex flex-wrap gap-2">
							{#each report.pictures as picture (picture.id)}
								<li><SentPictureTile {picture} openLabel={pictures.openLabel(picture)} goneText={pictures.goneText} /></li>
							{/each}
						</ul>
					{/if}
					{#if actions}<div data-slot="report-actions" class="mt-3 flex flex-wrap items-center gap-2">{@render actions(report, reload)}</div>{/if}
				</li>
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
