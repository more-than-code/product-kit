<script lang="ts" module>
	export type ApprovalSwitch = {
		kind: string;
		label: string;
		hint?: string;
		/** Always asks: shown with those words in place of a switch, whatever `values` says. */
		locked?: boolean;
	};
</script>

<script lang="ts">
	import { Badge } from "../badge/index.js";
	import { Notice } from "../notice/index.js";
	import { Switch } from "../switch/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { withoutAsking } from "./choices.js";

	/**
	 * Which kinds of change wait for the person, one switch each. It shows `values` and never flips by
	 * itself: `onchange` asks, the product saves and passes the saved `values` back, so a failed save
	 * leaves the switch where it was. A kind that `values` lacks shows on, as `server/approval` holds it.
	 * With `name`, a form around it posts one field of that name for each kind that is off.
	 */
	let {
		items,
		values,
		disabled = false,
		error,
		name,
		onchange,
		class: className,
	}: {
		items: ApprovalSwitch[];
		values: Record<string, boolean>;
		disabled?: boolean;
		/** A change that was not saved. */
		error?: string;
		/** The form field's name, such as `without_asking`. */
		name?: string;
		onchange: (kind: string, checked: boolean) => void;
		class?: string;
	} = $props();

	const uid = $props.id();
</script>

<div data-slot="approval-switches" class={cn("flex flex-col gap-2", className)}>
	<div class="divide-y divide-border rounded-lg border border-border bg-card text-card-foreground">
		{#each items as item, i (item.kind)}
			<div data-kind={item.kind} class="flex min-w-0 items-center gap-3 px-4 py-3 max-sm:min-h-11">
				<div class="min-w-0 flex-1">
					<svelte:element this={item.locked ? "p" : "label"} id="{uid}-{i}-label" for={item.locked ? undefined : `${uid}-${i}`} class="block text-sm wrap-anywhere">{item.label}</svelte:element>
					{#if item.hint}<p id="{uid}-{i}-hint" class="text-xs text-muted-foreground wrap-anywhere">{item.hint}</p>{/if}
				</div>
				{#if item.locked}
					<Badge variant="outline" class="text-muted-foreground">{kitText("approval_always_asks")}</Badge>
				{:else}
					<Switch
						id="{uid}-{i}"
						class="max-sm:after:-inset-y-3.5"
						aria-labelledby="{uid}-{i}-label"
						aria-describedby={item.hint ? `${uid}-${i}-hint` : undefined}
						{disabled}
						bind:checked={() => values[item.kind] ?? true, (checked) => onchange(item.kind, checked)}
					/>
				{/if}
			</div>
		{/each}
	</div>
	{#if name}
		{#each withoutAsking(items, values) as kind (kind)}<input type="hidden" {name} value={kind} />{/each}
	{/if}
	{#if error}<Notice tone="error" text={error} />{/if}
</div>
