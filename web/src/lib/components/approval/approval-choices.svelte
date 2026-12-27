<script lang="ts">
	import ChevronRight from "@lucide/svelte/icons/chevron-right";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import ApprovalSwitches, { type ApprovalSwitch } from "./approval-switches.svelte";
	import { withoutAsking } from "./choices.js";

	/**
	 * What one connected app may save without asking: a closed line that says how it stands now, and the
	 * list under it (README, "The choices of a connected app"). It goes on the connect screen, in
	 * `ConsentCard`'s children, and under each app in Settings. The product names the areas and lists only
	 * those the app may reach. Like `ApprovalSwitches` it shows `values` and never flips by itself.
	 *
	 * Leave it off the connect screen of an app that named itself: that app asks first until the person
	 * changes it in Settings.
	 */
	let {
		items,
		values,
		title,
		hint,
		open = $bindable(false),
		disabled = false,
		error,
		name,
		onchange,
		class: className,
	}: {
		/** The areas, new records (`creates`), then what always asks (`locked`). */
		items: ApprovalSwitch[];
		/** Whether each one asks first. One that is missing asks. */
		values: Record<string, boolean>;
		/** Default "Changes it makes". */
		title?: string;
		/** Above the list. Default "On: it asks you first. Off: it saves without asking." */
		hint?: string;
		open?: boolean;
		disabled?: boolean;
		/** A change that was not saved. */
		error?: string;
		/** The form field's name on a connect screen that posts a form. */
		name?: string;
		onchange: (kind: string, checked: boolean) => void;
		class?: string;
	} = $props();

	const uid = $props.id();
	const free = $derived(withoutAsking(items, values));
	const names = $derived(items.filter((item) => free.includes(item.kind)).map((item) => item.label));
	// The error is in the list, so a list closed while it was saving opens again to say so.
	$effect(() => {
		if (error) open = true;
	});
</script>

<!-- Closed, a <details> keeps its form fields, and it opens without JavaScript. The switches need it: until
     then the form posts what they show. -->
<details bind:open data-slot="approval-choices" class={cn("group/choices rounded-lg border border-border text-sm", className)}>
	<summary
		class="flex min-h-11 cursor-pointer list-none items-center gap-3 rounded-lg px-4 py-3 hover:bg-muted/50 focus-visible:outline-2 focus-visible:outline-ring [&::-webkit-details-marker]:hidden"
	>
		<span class="min-w-0 flex-1 wrap-anywhere">
			<span id="{uid}-title" class="block font-medium">{title ?? kitText("approval_choices")}</span>
			<span data-slot="approval-choices-now" class="block text-muted-foreground">
				{names.length ? kitText("approval_choices_except", { names: names.join(kitText("methods_comma")) }) : kitText("approval_choices_ask")}
			</span>
		</span>
		<span class="flex shrink-0 items-center gap-1 font-medium">
			{kitText(open ? "approval_choices_hide" : "approval_choices_choose")}
			<ChevronRight class="size-4 group-open/choices:rotate-90" aria-hidden="true" />
		</span>
	</summary>
	<div role="group" aria-labelledby="{uid}-title" aria-describedby="{uid}-hint" class="flex flex-col gap-2 p-2 pt-0">
		<p id="{uid}-hint" class="px-2 text-xs text-muted-foreground wrap-anywhere">{hint ?? kitText("approval_choices_hint")}</p>
		<ApprovalSwitches {items} {values} {disabled} {error} {name} {onchange} />
	</div>
</details>
