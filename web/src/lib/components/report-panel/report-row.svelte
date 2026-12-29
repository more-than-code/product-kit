<script lang="ts">
	import type { Snippet } from "svelte";
	import ChevronDown from "@lucide/svelte/icons/chevron-down";
	import { cn } from "../../utils.js";
	import type { ReportListProps, SentPicture, SentReport } from "./report-list.svelte";
	import SentPictureTile from "./sent-picture.svelte";

	/** One report of a `ReportList`: a row whose button opens the rest of it in place. Not exported. */
	let {
		report,
		kindLabel,
		date,
		level,
		pictures,
		additions,
		formatDate,
		actions,
	}: {
		report: SentReport;
		kindLabel: string;
		date: string;
		level: 2 | 3;
		pictures: ReportListProps["pictures"];
		additions: ReportListProps["additions"];
		formatDate: ReportListProps["formatDate"];
		actions?: Snippet;
	} = $props();

	const uid = $props.id();
	let open = $state(false);
	/** Made on the first press, so its pictures load only then, and kept, so a form in `actions` keeps what was typed. */
	let made = $state(false);
</script>

{#snippet tiles(list: SentPicture[] | undefined)}
	{#if pictures && list?.length}
		<ul data-slot="sent-pictures" aria-label={pictures.listLabel} class="mt-3 flex flex-wrap gap-2">
			{#each list as picture (picture.id)}
				<li><SentPictureTile {picture} openLabel={pictures.openLabel(picture)} goneText={pictures.goneText} /></li>
			{/each}
		</ul>
	{/if}
{/snippet}

<li data-report-id={report.id} data-state={open ? "open" : "closed"} class="min-w-0">
	<svelte:element this={level === 2 ? "h2" : "h3"} class="text-sm font-medium">
		<button
			type="button"
			data-report="toggle"
			aria-expanded={open}
			aria-controls={made ? uid : undefined}
			class="flex min-h-11 w-full cursor-pointer items-center gap-3 px-4 py-2.5 text-start outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset @lg/report-list:py-3"
			onclick={() => {
				open = !open;
				made = true;
			}}
		>
			<span class="flex min-w-0 flex-1 flex-col @lg/report-list:flex-row @lg/report-list:items-baseline @lg/report-list:gap-4">
				<span class={cn("min-w-0 @lg/report-list:flex-1", open ? "wrap-anywhere" : "truncate")}>{report.title}</span>
				{" "}
				<span class="text-xs font-normal text-muted-foreground @lg/report-list:shrink-0">
					{kindLabel} · <time datetime={report.createdAt}>{date}</time>
				</span>
			</span>
			<ChevronDown class={cn("size-4 shrink-0 text-muted-foreground motion-safe:transition-transform", open && "rotate-180")} aria-hidden="true" />
		</button>
	</svelte:element>
	{#if made}
		<div id={uid} data-slot="report-content" hidden={!open} class="px-4 pb-4">
			{#if report.details}<p class="text-sm wrap-anywhere whitespace-pre-wrap text-muted-foreground">{report.details}</p>{/if}
			{@render tiles(report.pictures)}
			{#if additions && report.additions?.length}
				<ul data-slot="sent-additions" aria-label={additions.listLabel} class="mt-3 flex flex-col gap-3 border-t pt-3">
					{#each report.additions as addition, i (i)}
						<li class="min-w-0">
							<p class="text-xs text-muted-foreground">
								<time datetime={addition.createdAt}>{additions.addedLabel(formatDate(addition.createdAt))}</time>{#if addition.pictures}{" · "}{additions.picturesLabel(addition.pictures)}{/if}
							</p>
							{#if addition.note}<p class="text-sm wrap-anywhere whitespace-pre-wrap text-muted-foreground">{addition.note}</p>{/if}
							{@render tiles(addition.pictureList)}
						</li>
					{/each}
				</ul>
			{/if}
			{#if actions}<div data-slot="report-actions" class="mt-3 flex flex-wrap items-center gap-2">{@render actions()}</div>{/if}
		</div>
	{/if}
</li>
