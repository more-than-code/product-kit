<script lang="ts" module>
	export type NoticeTone = "info" | "warning" | "error" | "success";
</script>

<script lang="ts">
	import type { Snippet } from "svelte";
	import CircleAlert from "@lucide/svelte/icons/circle-alert";
	import CircleCheck from "@lucide/svelte/icons/circle-check";
	import Info from "@lucide/svelte/icons/info";
	import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
	import X from "@lucide/svelte/icons/x";
	import * as Alert from "../alert/index.js";
	import { Button } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * A notice in a tone (DD's): an icon per tone, the text or children, and an optional close
	 * button. Errors are `role="alert"`, the rest `role="status"` (Deploybot's rule). The tones use
	 * the theme names `info`, `warning`, `success` and shadcn's `destructive`, which each product
	 * defines in its `app.css`.
	 */
	let {
		tone = "info",
		text,
		children,
		onclose,
		closeLabel,
		class: className,
	}: {
		tone?: NoticeTone;
		text?: string;
		children?: Snippet;
		onclose?: () => void;
		closeLabel?: string;
		class?: string;
	} = $props();

	const toneClass: Record<NoticeTone, string> = {
		info: "border-info/40 text-info",
		warning: "border-warning/40 text-warning",
		error: "border-destructive/40 text-destructive",
		success: "border-success/40 text-success",
	};
</script>

<Alert.Root data-slot="notice" data-tone={tone} role={tone === "error" ? "alert" : "status"} class={cn(toneClass[tone], className)}>
	{#if tone === "error"}<CircleAlert />{:else if tone === "warning"}<TriangleAlert />{:else if tone === "success"}<CircleCheck />{:else}<Info />{/if}
	<Alert.Description class={cn("text-foreground break-words whitespace-pre-wrap", onclose && "pr-8")}>
		{#if children}{@render children()}{:else}{text}{/if}
	</Alert.Description>
	{#if onclose}
		<Button variant="ghost" size="icon-sm" class="absolute top-1 right-1" aria-label={closeLabel ?? kitText("dismiss")} onclick={onclose}><X /></Button>
	{/if}
</Alert.Root>
