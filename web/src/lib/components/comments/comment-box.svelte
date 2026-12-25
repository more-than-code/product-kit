<script lang="ts">
	import type { Snippet } from "svelte";
	import { Button } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { Label } from "../label/index.js";
	import { Textarea } from "../textarea/index.js";
	import { commentErrorText, MAX_COMMENT } from "./comments.svelte.js";

	// The box of a new comment or an answer. What was typed stays until it is saved.
	const uid = $props.id();
	let {
		label,
		sendLabel,
		send,
		oncancel,
		autofocus = false,
		text = $bindable(""),
		notice,
		children,
	}: {
		label: string;
		sendLabel: string;
		send: (text: string) => Promise<unknown>;
		oncancel?: () => void;
		autofocus?: boolean;
		/** What is typed, kept by the panel, so that it outlives the box. */
		text?: string;
		/** Something to know before sending. */
		notice?: string;
		/** Between the box and its buttons. */
		children?: Snippet;
	} = $props();

	let busy = $state(false);
	let failure = $state.raw<{ error: unknown } | null>(null);
	let box = $state<HTMLTextAreaElement | null>(null);
	$effect(() => {
		if (autofocus) box?.focus();
	});

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		if (text.trim() === "") return void box?.focus();
		busy = true;
		failure = null;
		try {
			await send(text);
			text = "";
		} catch (error) {
			failure = { error };
		} finally {
			busy = false;
		}
	}
</script>

<form class="flex min-w-0 flex-col gap-2" onsubmit={submit}>
	<Label for="{uid}-text" class="wrap-anywhere">{label}</Label>
	<Textarea id="{uid}-text" bind:ref={box} bind:value={text} rows={2} maxlength={MAX_COMMENT} aria-describedby={failure ? `${uid}-error` : undefined} />
	{@render children?.()}
	{#if notice && !failure}<p role="status" class="text-sm">{notice}</p>{/if}
	{#if failure}<p id="{uid}-error" role="alert" class="text-destructive text-sm">{commentErrorText(failure.error)}</p>{/if}
	<div class="flex flex-wrap gap-2">
		<!-- Not disabled while it saves, so it keeps the focus. -->
		<Button type="submit" size="sm" aria-busy={busy}>{sendLabel}</Button>
		{#if oncancel}<Button variant="outline" size="sm" onclick={oncancel}>{kitText("cancel")}</Button>{/if}
	</div>
</form>
