<script lang="ts" generics="Item extends VersionItem">
	import { tick, type Snippet } from "svelte";
	import LoaderCircle from "@lucide/svelte/icons/loader-circle";
	import { Badge } from "../badge/index.js";
	import { Button } from "../button/index.js";
	import { Confirm } from "../confirm/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { Notice } from "../notice/index.js";
	import VisibleText from "../text-diff/visible-text.svelte";
	import { cn } from "../../utils.js";
	import { byText, restoreErrorText, savedAt, type VersionItem } from "./versions.js";

	/**
	 * A record's saved versions, newest first (`server/versions`): the number, who saved it, when and
	 * the note, with Compare and Restore on each row. Restore asks first. The product loads the
	 * versions, and its marks, such as "Approved", go in `badges`. Every string is shown as text.
	 */
	let {
		versions,
		more = false,
		onmore,
		oncompare,
		onrestore,
		badges,
		formatDate = savedAt,
		class: className,
	}: {
		/** The newest first, as `List` answers them. */
		versions: readonly Item[];
		/** There are older ones that are not in `versions`: the answer had `next`. */
		more?: boolean;
		/** Loads the older ones and adds them to `versions`. Reject when it failed. */
		onmore?: () => Promise<unknown>;
		/** Shows this version beside the one before it, in a `VersionCompare`. */
		oncompare?: (version: Item) => void;
		/** Saves this version again as the newest, for a person who may. A refusal is thrown. */
		onrestore?: (version: Item) => Promise<unknown>;
		/** The product's marks beside the number: "Approved", "Published". */
		badges?: Snippet<[Item]>;
		/** The date and time in the person's own format. */
		formatDate?: (iso: string) => string;
		class?: string;
	} = $props();

	let list = $state<HTMLElement | null>(null);
	let older = $state<"idle" | "loading" | "failed">("idle");
	let asked = $state.raw<Item | null>(null);
	let open = $state(false);
	let refused = $state<{ error: unknown } | null>(null);

	async function showOlder() {
		if (older === "loading") return;
		const known = versions.length;
		older = "loading";
		try {
			await onmore?.();
			older = "idle";
		} catch {
			older = "failed"; // what failed is the product's to log
			return;
		}
		await tick();
		// The focus follows to what is new: the button may be gone.
		(list?.children[known] as HTMLElement | undefined)?.focus();
	}

	async function restore() {
		if (!asked) return;
		refused = null;
		try {
			await onrestore?.(asked);
		} catch (error) {
			refused = { error };
			return;
		}
		open = false;
	}
</script>

<div data-slot="version-list" class={cn("flex min-w-0 flex-col gap-3", className)}>
	{#if versions.length === 0}
		<p class="text-muted-foreground text-sm">{kitText("versions_none")}</p>
	{:else}
		<ul bind:this={list} aria-label={kitText("versions")} class="bg-card text-card-foreground divide-y rounded-lg border">
			{#each versions as version, i (version.number)}
				<li tabindex="-1" data-version={version.number} class="flex min-w-0 flex-col gap-2 px-4 py-3 outline-none sm:flex-row sm:items-start sm:gap-4">
					<div class="flex min-w-0 flex-1 flex-col gap-1 text-sm">
						<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
							<span class="font-medium">{kitText("version_number", { number: version.number })}</span>
							{#if i === 0}<Badge variant="outline">{kitText("version_newest")}</Badge>{/if}
							{@render badges?.(version)}
						</div>
						<div class="text-muted-foreground flex flex-wrap items-center gap-x-2 gap-y-1">
							<bdi class="min-w-0 wrap-anywhere">{byText(version.by)}</bdi>
							{#if version.by.agent}<Badge variant="secondary">{kitText("agent")}</Badge>{/if}
							<time datetime={version.at}>{formatDate(version.at)}</time>
						</div>
						{#if version.restoredFrom}<p class="text-muted-foreground">{kitText("version_restored_from", { number: version.restoredFrom })}</p>{/if}
						{#if version.note}<p dir="auto" class="wrap-anywhere whitespace-pre-wrap"><VisibleText text={version.note} /></p>{/if}
					</div>
					<div class="flex shrink-0 flex-wrap gap-2 empty:hidden">
						{#if oncompare && (i < versions.length - 1 || more)}
							<Button variant="outline" size="sm" aria-label={kitText("version_compare_one", { number: version.number })} onclick={() => oncompare(version)}
								>{kitText("version_compare")}</Button
							>
						{/if}
						{#if onrestore && i > 0}
							<Button
								variant="outline"
								size="sm"
								aria-label={kitText("version_restore_one", { number: version.number })}
								onclick={() => {
									asked = version;
									refused = null;
									open = true;
								}}>{kitText("version_restore")}</Button
							>
						{/if}
					</div>
				</li>
			{/each}
		</ul>
		{#if older === "failed"}<Notice tone="error" text={kitText("versions_older_failed")} />{/if}
		{#if more && onmore}
			<!-- Not disabled while it loads, so it keeps the focus. -->
			<Button variant="outline" class="self-start" aria-busy={older === "loading"} onclick={showOlder}
				>{#if older === "loading"}<LoaderCircle class="animate-spin" aria-hidden="true" />{/if}{kitText("versions_older")}</Button
			>
		{/if}
	{/if}
</div>

{#if onrestore}
	<Confirm
		bind:open
		title={kitText("version_restore_title", { number: asked?.number ?? "" })}
		message={kitText("version_restore_message")}
		confirmLabel={kitText("version_restore")}
		destructive={false}
		onconfirm={restore}
		onCloseAutoFocus={(event) => {
			// The restored version is a new first row, and the pressed button may be gone.
			event.preventDefault();
			const row = list?.querySelector<HTMLElement>(`[data-version="${asked?.number}"]`);
			(row?.querySelector<HTMLElement>("button:last-of-type") ?? row ?? (list?.firstElementChild as HTMLElement | null))?.focus();
		}}
	>
		{#snippet details()}
			{#if refused}<p role="alert" class="text-destructive text-sm">{restoreErrorText(refused.error)}</p>{/if}
		{/snippet}
	</Confirm>
{/if}
