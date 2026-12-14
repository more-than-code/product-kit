<script lang="ts">
	import type { ComponentProps } from "svelte";
	import { NotificationsBell } from "../lib/components/notifications-bell/index.js";

	let {
		open = $bindable(true),
		withIcon = true,
		withFooter = true,
		...rest
	}: Omit<ComponentProps<typeof NotificationsBell>, "icon" | "footer"> & { withIcon?: boolean; withFooter?: boolean } = $props();
</script>

{#snippet icon(row: { key: string })}
	<svg data-testid="icon-{row.key}"></svg>
{/snippet}
{#snippet footer(place: "popover" | "sheet")}
	<a href="/whats-new" data-testid="footer-{place}">See all changes</a>
{/snippet}

<NotificationsBell bind:open {...rest} icon={withIcon ? icon : undefined} footer={withFooter ? footer : undefined} />
