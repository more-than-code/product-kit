<script lang="ts">
	import { cn } from "../../utils.js";
	import { avatarInitial, avatarSrc } from "./account-menu.js";

	/**
	 * A person's round picture, or their name's first letter without one or when it does not load. It
	 * says nothing to a screen reader: the name stands beside it.
	 */
	let {
		name,
		src,
		class: className,
	}: {
		name: string;
		/** The address the API gave; one `avatarSrc` refuses shows the letter. */
		src?: string | null;
		/** The size, `size-6` unless it says another, and the letter's: `size-16 text-2xl`. */
		class?: string;
	} = $props();

	// The address whose picture failed to load: that one shows the letter, a new one is tried again.
	let failed = $state<string | null>(null);
	const shown = $derived.by(() => {
		const url = avatarSrc(src);
		return url === failed ? null : url;
	});
</script>

{#if shown}
	<img src={shown} alt="" data-slot="avatar" class={cn("size-6 shrink-0 rounded-full object-cover", className)} referrerpolicy="no-referrer" onerror={() => (failed = shown)} />
{:else}
	<span
		aria-hidden="true"
		data-slot="avatar"
		class={cn("bg-muted text-muted-foreground flex size-6 shrink-0 items-center justify-center rounded-full text-xs font-medium", className)}
		>{avatarInitial(name)}</span
	>
{/if}
