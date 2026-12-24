<script lang="ts">
	import { onDestroy } from "svelte";
	import Check from "@lucide/svelte/icons/check";
	import CircleAlert from "@lucide/svelte/icons/circle-alert";
	import RefreshCw from "@lucide/svelte/icons/refresh-cw";
	import { Button } from "../button/index.js";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * Reads an open page again in place, for `PageHeader`'s `actions` (Deploybot's). It shows that the read
	 * runs, then says how it ended, on the button and to a screen reader, so a press that changes nothing
	 * on the page still gets an answer. The read itself is the product's.
	 */
	let {
		onrefresh,
		label,
		refreshingLabel,
		refreshedLabel,
		failedLabel,
		class: className,
	}: {
		/** The page's own read. Return its promise. It failed when that rejects or resolves to `false`. */
		onrefresh: () => unknown;
		label?: string;
		refreshingLabel?: string;
		refreshedLabel?: string;
		/** On the button after a failed read, until the next press: say that it failed and that a press tries again. */
		failedLabel?: string;
		class?: string;
	} = $props();

	const REFRESHED_MS = 3_000;

	let state = $state<"idle" | "running" | "done" | "failed">("idle");
	let timer: ReturnType<typeof setTimeout> | undefined;
	let destroyed = false;

	const texts = $derived({
		idle: label ?? kitText("refresh"),
		running: refreshingLabel ?? kitText("refreshing"),
		done: refreshedLabel ?? kitText("refreshed"),
		failed: failedLabel ?? kitText("refresh_failed"),
	});
	// The button is as wide as the widest of these, so its neighbours stay put while it changes.
	const usual = $derived([texts.idle, texts.running, texts.done]);

	async function refresh() {
		if (state === "running") return;
		clearTimeout(timer);
		state = "running";
		let ok = false;
		try {
			ok = (await onrefresh()) !== false;
		} catch (error) {
			console.error("refresh-button: onrefresh failed", error);
		}
		if (destroyed) return;
		state = ok ? "done" : "failed";
		if (ok) timer = setTimeout(() => (state = "idle"), REFRESHED_MS);
	}

	onDestroy(() => {
		destroyed = true;
		clearTimeout(timer);
	});
</script>

<span data-slot="refresh-button" class="relative inline-flex max-w-full">
	<!-- `aria-disabled`, not `disabled`: a disabled button would lose the keyboard's focus. -->
	<Button variant="outline" class={className} onclick={refresh} aria-disabled={state === "running" || undefined}>
		<span class="grid">
			<span class="col-start-1 row-start-1 inline-flex items-center justify-center gap-1.5">
				{#if state === "done"}
					<Check aria-hidden="true" />
				{:else if state === "failed"}
					<CircleAlert class="text-destructive" aria-hidden="true" />
				{:else}
					<RefreshCw class={cn(state === "running" && "motion-safe:animate-spin")} aria-hidden="true" />
				{/if}
				{texts[state]}
			</span>
			{#if state !== "failed"}
				{#each usual as text}
					<!-- The start padding is the icon and its gap. -->
					<span class="invisible col-start-1 row-start-1 ps-5.5" aria-hidden="true">{text}</span>
				{/each}
			{/if}
		</span>
	</Button>
	<span class="sr-only" role="status">{state === "idle" ? "" : texts[state]}</span>
</span>
