<script lang="ts" module>
	export type ApprovalEffect = {
		key: string;
		/** What the row answers, the same on every page: "Writes on the host". */
		label: string;
		/** What happens, in a few words: "2 lines in the policy file". `null` says "Nothing", and is the only way to: never pass "". */
		headline: string | null;
		/** One or two sentences more. Say it for "Nothing" too: "The policy file stays as it is." */
		detail?: string;
		/** The row's mark: how many changes, or a clock for how long it lasts. A dot without it. */
		mark?: number | "time";
	};
</script>

<script lang="ts">
	import Clock from "@lucide/svelte/icons/clock";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { getApprovalView } from "./view.svelte.js";

	/**
	 * What approving does, in rows the product keeps the same on every page, in one order (README,
	 * "Approve pages"). A row where nothing happens stays and says "Nothing", so that "not touched" and
	 * "not mentioned" never look alike. The compact view names those in one last row, and leaves out the
	 * sentence about how long it lasts unless the decision is high. Every string is shown as text.
	 */
	let {
		effects,
		title,
		class: className,
	}: {
		effects: ApprovalEffect[];
		/** Default "What approving does", in a `SaveCard` "What saving does". */
		title?: string;
		class?: string;
	} = $props();

	const uid = $props.id();
	const view = getApprovalView();
	const compact = $derived(view?.compact ?? false);
	const happens = $derived(effects.filter((effect) => effect.headline !== null));
	const unchanged = $derived(effects.filter((effect) => effect.headline === null));
</script>

{#snippet mark(effect: ApprovalEffect | null)}
	<span
		aria-hidden="true"
		class={cn(
			"absolute flex h-5 min-w-5 items-center justify-center rounded-full text-xs font-semibold",
			compact ? "top-2 left-3" : "top-3 left-4",
			effect ? "bg-primary text-primary-foreground" : "border text-muted-foreground",
		)}
	>
		{#if !effect}–{:else if effect.mark === "time"}<Clock class="size-3.5" />{:else if effect.mark !== undefined}{effect.mark}{:else}<span class="size-1.5 rounded-full bg-current"></span>{/if}
	</span>
{/snippet}

<div data-slot="approval-effects" class={cn("flex flex-col gap-2 text-sm", className)}>
	<p id="{uid}-title" class={compact ? "sr-only" : "font-medium wrap-anywhere"}>{title ?? kitText(view?.saving ? "save_effects" : "approval_effects")}</p>
	<dl aria-labelledby="{uid}-title" class="divide-y divide-border overflow-hidden rounded-lg border">
		{#if compact}
			{#each happens as effect (effect.key)}
				<div data-effect={effect.key} data-nothing="false" class="relative py-2 pr-3 pl-10 wrap-anywhere">
					<dt class="inline text-muted-foreground">{@render mark(effect)}{kitText("approval_label", { name: effect.label })}</dt>
					<dd class="inline">
						<span class="font-semibold">{effect.headline}</span>
						{#if effect.detail && (effect.mark !== "time" || view?.high)}<span class="block text-muted-foreground">{effect.detail}</span>{/if}
					</dd>
				</div>
			{/each}
			{#if unchanged.length}
				<div data-nothing="true" class="relative bg-muted/50 py-2 pr-3 pl-10 text-muted-foreground wrap-anywhere">
					<dt class="inline">{@render mark(null)}{kitText("approval_label", { name: kitText("approval_nothing") })}</dt>
					<dd class="inline">{unchanged.map((effect) => effect.label).join(" · ")}</dd>
				</div>
			{/if}
		{:else}
			{#each effects as effect (effect.key)}
				{@const nothing = effect.headline === null}
				<div data-effect={effect.key} data-nothing={nothing} class={cn("relative py-3 pr-4 pl-12", nothing && "bg-muted/50")}>
					<dt class="text-xs text-muted-foreground wrap-anywhere">{@render mark(nothing ? null : effect)}{effect.label}</dt>
					<dd class="mt-0.5 wrap-anywhere">
						<span class={cn("block", nothing ? "text-muted-foreground" : "font-semibold")}>{effect.headline ?? kitText("approval_nothing")}</span>
						{#if effect.detail}<span class="mt-0.5 block text-muted-foreground">{effect.detail}</span>{/if}
					</dd>
				</div>
			{/each}
		{/if}
	</dl>
</div>
