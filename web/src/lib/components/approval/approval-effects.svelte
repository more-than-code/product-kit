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

	/**
	 * What approving does, in rows the product keeps the same on every page, in one order (README,
	 * "Approve pages"). A row where nothing happens stays and says "Nothing", so that "not touched" and
	 * "not mentioned" never look alike. Every string is shown as text.
	 */
	let {
		effects,
		title,
		class: className,
	}: {
		effects: ApprovalEffect[];
		/** Default "What approving does". */
		title?: string;
		class?: string;
	} = $props();

	const uid = $props.id();
</script>

<div data-slot="approval-effects" class={cn("flex flex-col gap-2 text-sm", className)}>
	<p id="{uid}-title" class="font-medium wrap-anywhere">{title ?? kitText("approval_effects")}</p>
	<dl aria-labelledby="{uid}-title" class="divide-y divide-border overflow-hidden rounded-lg border">
		{#each effects as effect (effect.key)}
			{@const nothing = effect.headline === null}
			<div data-effect={effect.key} data-nothing={nothing} class={cn("relative py-3 pr-4 pl-12", nothing && "bg-muted/50")}>
				<dt class="text-xs text-muted-foreground wrap-anywhere">
					<span
						aria-hidden="true"
						class={cn(
							"absolute top-3 left-4 flex h-5 min-w-5 items-center justify-center rounded-full text-xs font-semibold",
							nothing ? "border text-muted-foreground" : "bg-primary text-primary-foreground",
						)}
					>
						{#if nothing}–{:else if effect.mark === "time"}<Clock class="size-3.5" />{:else if effect.mark !== undefined}{effect.mark}{:else}<span class="size-1.5 rounded-full bg-current"></span>{/if}
					</span>
					{effect.label}
				</dt>
				<dd class="mt-0.5 wrap-anywhere">
					<span class={cn("block", nothing ? "text-muted-foreground" : "font-semibold")}>{effect.headline ?? kitText("approval_nothing")}</span>
					{#if effect.detail}<span class="mt-0.5 block text-muted-foreground">{effect.detail}</span>{/if}
				</dd>
			</div>
		{/each}
	</dl>
</div>
