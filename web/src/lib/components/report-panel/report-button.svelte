<script lang="ts">
	import type { ComponentProps } from "svelte";
	import MessageSquareWarning from "@lucide/svelte/icons/message-square-warning";
	import { Button } from "../button/index.js";

	/**
	 * The icon button beside Settings that opens the `ReportPanel`. It only calls `onclick`: open the
	 * panel, or do what the product does for a person who is not signed in. Other attributes go on the
	 * button.
	 */
	let {
		label,
		onclick,
		variant = "ghost",
		size = "icon-lg",
		...rest
	}: Omit<ComponentProps<typeof Button>, "children" | "href" | "onclick"> & {
		/** The button's name and tooltip: "Report a problem or an idea". */
		label: string;
		onclick: () => void;
	} = $props();
</script>

<Button
	aria-haspopup="dialog"
	{...rest}
	{variant}
	{size}
	aria-label={label}
	title={label}
	onclick={(event: MouseEvent) => {
		// Safari never focuses a clicked button, and the panel gives the focus back to what had it.
		(event.currentTarget as HTMLElement).focus();
		onclick();
	}}><MessageSquareWarning aria-hidden="true" /></Button
>
