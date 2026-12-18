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
		noId = false,
	}: {
		items: RowMenuItem[];
		onrow: () => void;
		onaction?: () => void;
		blockedReason?: string | null;
		href?: string;
		/** Leave RowMenu's id out, as most apps do. */
		noId?: boolean;
	} = $props();
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div data-row onclick={onrow}>
	<RowAction label="Edit api" icon={Pencil} onclick={onaction} {blockedReason} {href} />
	<RowMenu id={noId ? undefined : "menu-api"} label="More actions for api" subject="api" {items} />
</div>
