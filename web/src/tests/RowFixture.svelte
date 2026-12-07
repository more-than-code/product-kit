<script lang="ts">
	import type { RowMenuItem } from "../lib/components/row-menu/index.js";
	import { RowMenu } from "../lib/components/row-menu/index.js";
	import { RowAction } from "../lib/components/row-action/index.js";
	import Pencil from "@lucide/svelte/icons/pencil";

	let {
		items,
		onrow,
		onaction,
		blockedReason = null,
		href,
	}: {
		items: RowMenuItem[];
		onrow: () => void;
		onaction?: () => void;
		blockedReason?: string | null;
		href?: string;
	} = $props();
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div data-row onclick={onrow}>
	<RowAction label="Edit api" icon={Pencil} onclick={onaction} {blockedReason} {href} />
	<RowMenu id="menu-api" label="More actions for api" subject="api" {items} />
</div>
