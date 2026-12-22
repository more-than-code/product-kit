<script lang="ts" module>
	export type ApprovalSwitch = { kind: string; label: string; hint?: string };
</script>

<script lang="ts">
	import { Notice } from "../notice/index.js";
	import { Switch } from "../switch/index.js";
	import { cn } from "../../utils.js";

	/**
	 * Which kinds of change wait for the person, one switch each. It shows `values` and never flips by
	 * itself: `onchange` asks, the product saves and passes the saved `values` back, so a failed save
	 * leaves the switch where it was. A kind that `values` lacks shows on, as `server/approval` holds it.
	 */
	let {
		items,
		values,
		disabled = false,
		error,
		onchange,
		class: className,
	}: {
		items: ApprovalSwitch[];
		values: Record<string, boolean>;
		disabled?: boolean;
		/** A change that was not saved. */
		error?: string;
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
					<label id="{uid}-{i}-label" for="{uid}-{i}" class="block text-sm wrap-anywhere">{item.label}</label>
					{#if item.hint}<p id="{uid}-{i}-hint" class="text-xs text-muted-foreground wrap-anywhere">{item.hint}</p>{/if}
				</div>
				<Switch
					id="{uid}-{i}"
					class="max-sm:after:-inset-y-3.5"
					aria-labelledby="{uid}-{i}-label"
					aria-describedby={item.hint ? `${uid}-${i}-hint` : undefined}
					{disabled}
					bind:checked={() => values[item.kind] ?? true, (checked) => onchange(item.kind, checked)}
				/>
			</div>
		{/each}
	</div>
	{#if error}<Notice tone="error" text={error} />{/if}
</div>
