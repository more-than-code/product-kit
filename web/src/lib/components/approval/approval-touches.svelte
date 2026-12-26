<script lang="ts">
	import type { Component } from "svelte";
	import BookOpen from "@lucide/svelte/icons/book-open";
	import Database from "@lucide/svelte/icons/database";
	import FileText from "@lucide/svelte/icons/file-text";
	import Key from "@lucide/svelte/icons/key";
	import Lock from "@lucide/svelte/icons/lock";
	import SquarePlay from "@lucide/svelte/icons/square-play";
	import Users from "@lucide/svelte/icons/users";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { SEVERITY_TONE, TONE_BOX, TONE_TEXT, shownSeverity, shownTouches, type ApprovalImpact, type ApprovalTouch } from "./impact.js";

	/**
	 * What a decision touches: the product's whole strip in one fixed order, the touched ones lit in the
	 * level's colour and the others struck out, then the names of the ones not touched (README, "Approve
	 * pages"). `ApprovalCard` and `ConsentCard` draw it from their `impact`.
	 */
	let { impact, class: className }: { impact: Pick<ApprovalImpact, "severity" | "touches">; class?: string } = $props();

	const ICONS: Record<ApprovalTouch, Component<{ class?: string }>> = {
		access: Key,
		host_files: FileText,
		programs: SquarePlay,
		secrets: Lock,
		data: Database,
		sharing: Users,
		skills: BookOpen,
	};

	const uid = $props.id();
	const tone = $derived(SEVERITY_TONE[shownSeverity(impact.severity)]);
	const strip = $derived(shownTouches(impact.touches));
	const untouched = $derived(strip.filter((item) => !item.touched).map((item) => kitText(`approval_touch_${item.touch}`)));
</script>

{#if strip.length}
	<div data-slot="approval-touches" class={cn("flex flex-col gap-2 text-sm", className)}>
		<p id="{uid}-label" class="font-medium">{kitText("approval_touches")}</p>
		<ul aria-labelledby="{uid}-label" class="grid grid-cols-[repeat(auto-fit,minmax(3.5rem,1fr))] gap-1.5">
			{#each strip as { touch, touched } (touch)}
				{@const Icon = ICONS[touch]}
				<!-- The line under the strip names the struck out ones, so a screen reader hears each once. -->
				<li
					data-touch={touch}
					data-touched={touched}
					aria-hidden={touched ? undefined : "true"}
					class={cn(
						"flex min-w-0 flex-col items-center gap-1 rounded-md border py-2 text-center text-[0.6875rem] leading-4",
						touched ? cn("font-semibold", TONE_BOX, tone) : "text-muted-foreground",
					)}
				>
					<span class={cn("relative", touched && TONE_TEXT)}>
						<Icon class="size-5" />
						{#if !touched}
							<svg viewBox="0 0 24 24" class="absolute -inset-0.5 size-6" aria-hidden="true"><path d="M3 21 21 3" class="stroke-card" stroke-width="4.5" /><path d="M3 21 21 3" stroke="currentColor" stroke-width="2" stroke-linecap="round" /></svg>
						{/if}
					</span>
					<span class={cn("max-w-full wrap-break-word", touched && TONE_TEXT)}>{kitText(`approval_touch_${touch}`)}</span>
				</li>
			{/each}
		</ul>
		{#if untouched.length}
			<p data-slot="approval-untouched" class="text-xs text-muted-foreground">
				{kitText("approval_untouched", { names: untouched.join(kitText("approval_untouched_join")) })}
			</p>
		{/if}
	</div>
{/if}
