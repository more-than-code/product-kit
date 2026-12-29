<script lang="ts">
	import * as NativeSelect from "../native-select/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { VerifiedBadge } from "../verified-badge/index.js";
	import { orgName, type SwitchOrg } from "./org-text.js";

	/**
	 * The organization the person works in, and the switch to another. Their account comes first, by
	 * the email address or username they signed up with; the others keep the product's order. Nothing
	 * shows for fewer than two. Place it in `AppShell`'s `context`, and on a phone in `AccountMenu`'s
	 * `extra("sheet")` with `showLabel`.
	 */
	const uid = $props.id();
	let {
		orgs,
		value,
		onswitch,
		label,
		showLabel = false,
		disabled = false,
		class: className,
	}: {
		orgs: readonly SwitchOrg[];
		/** The id of the current organization. The switch shows it until the product changes it. */
		value: string;
		onswitch: (id: string) => void;
		/** "Organization", for another word. */
		label?: string;
		/** Show the label above the switch; otherwise only a screen reader has it. */
		showLabel?: boolean;
		disabled?: boolean;
		class?: string;
	} = $props();

	const sorted = $derived([...orgs.filter((o) => o.personal), ...orgs.filter((o) => !o.personal)]);

	const verified = $derived(orgs.find((o) => o.id === value)?.verified);

	let select = $state<HTMLSelectElement | null>(null);

	function choose(id: string) {
		if (id === value) return;
		onswitch(id);
		// The product may ask first or fail, so the switch moves when `value` does.
		if (select) select.value = value;
	}
</script>

{#if orgs.length > 1}
	<div data-slot="org-switch" class={cn("flex min-w-0 flex-col gap-1.5", className)}>
		<label for="{uid}-org" class={showLabel ? "text-muted-foreground text-sm" : "sr-only"}>{label ?? kitText("org_switch")}</label>
		<div class="flex min-w-0 items-center gap-1">
			<NativeSelect.Root id="{uid}-org" bind:ref={select} class="w-full" selectClass="text-ellipsis" {disabled} bind:value={() => value, choose}>
				{#each sorted as org (org.id)}
					<NativeSelect.Option value={org.id}>{orgName(org)}</NativeSelect.Option>
				{/each}
			</NativeSelect.Root>
			<!-- An option holds text only, so the badge stands beside the switch. -->
			<VerifiedBadge {verified} class="max-sm:mx-0" />
		</div>
	</div>
{/if}
