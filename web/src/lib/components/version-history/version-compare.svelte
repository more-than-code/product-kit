<script lang="ts">
	import { kitText } from "../i18n/kit-text.svelte.js";
	import * as NativeSelect from "../native-select/index.js";
	import { ErrorState, LoadingState } from "../state/index.js";
	import { TextDiff } from "../text-diff/index.js";
	import { cn } from "../../utils.js";
	import { savedAt, type VersionItem } from "./versions.js";

	/**
	 * What changed between two versions of a record, which the person picks: at first the newest and the
	 * one before it. `text` turns a version into the text to compare; a version never changes, so each
	 * is read once. Use one for each record: `{#key record.id}` where the page can move to another.
	 */
	const uid = $props.id();
	let {
		versions,
		more = false,
		text,
		from = $bindable(),
		to = $bindable(),
		label,
		words = false,
		formatDate = savedAt,
		class: className,
		diffClass,
	}: {
		/** The newest first, as in `VersionList`. */
		versions: readonly VersionItem[];
		/** There are older ones that are not in `versions`. */
		more?: boolean;
		/** Reads one version and answers it as text, such as JSON with one field on a line. Reject when it failed. */
		text: (number: number) => Promise<string>;
		/** The older side; unset, the version before `to`. 0 is the empty record before the first. */
		from?: number;
		/** The newer side; unset, the newest. */
		to?: number;
		/** What is compared, for a screen reader: the record's name. */
		label: string;
		/** Marks the changed words inside a line, for prose. */
		words?: boolean;
		formatDate?: (iso: string) => string;
		class?: string;
		/** On the `TextDiff`: `font-sans`, or a height with `overflow-y-auto`. */
		diffClass?: string;
	} = $props();

	const newer = $derived(to ?? versions[0]?.number ?? 0);
	const before = $derived(versions.find((v) => v.number < newer)?.number ?? (more ? newer - 1 : 0));
	const older = $derived(from ?? before);
	// A version of an older page is not in the list yet; it can still be the one chosen.
	const choices = $derived(
		[...new Set([...versions.map((v) => v.number), newer, older])]
			.filter((number) => number > 0)
			.sort((a, b) => b - a)
			.map((number) => ({ number, at: versions.find((v) => v.number === number)?.at }))
	);

	const read = new Map<number, Promise<string>>();
	function textOf(number: number): Promise<string> {
		if (number === 0) return Promise.resolve("");
		let known = read.get(number);
		if (!known) {
			known = text(number);
			read.set(number, known);
			known.catch(() => read.delete(number)); // so Try again asks again
		}
		return known;
	}

	let shown = $state.raw<{ older: number; newer: number; before: string; after: string } | null>(null);
	let failed = $state(false);
	let asked = 0;
	async function load(a: number, b: number) {
		const mine = ++asked;
		failed = false;
		try {
			const [first, second] = await Promise.all([textOf(a), textOf(b)]);
			if (mine === asked) shown = { older: a, newer: b, before: first, after: second };
		} catch {
			if (mine === asked) failed = true; // what failed is the product's to log
		}
	}
	$effect(() => {
		if (newer > 0) void load(older, newer);
		return () => void asked++;
	});
	const ready = $derived(shown?.older === older && shown.newer === newer ? shown : null);
</script>

{#snippet choice(id: string, name: string, value: number, pick: (number: number) => void)}
	<div class="flex min-w-0 flex-1 flex-col gap-1">
		<label for={id} class="text-muted-foreground text-xs">{name}</label>
		<NativeSelect.Root {id} class="w-full" bind:value={() => String(value), (next) => pick(Number(next))}>
			{#each choices as { number, at } (number)}
				<NativeSelect.Option value={String(number)}
					>{at ? kitText("version_option", { number, date: formatDate(at) }) : kitText("version_number", { number })}</NativeSelect.Option
				>
			{/each}
			{#if !more || value === 0}<NativeSelect.Option value="0">{kitText("version_empty")}</NativeSelect.Option>{/if}
		</NativeSelect.Root>
	</div>
{/snippet}

<div data-slot="version-compare" class={cn("flex min-w-0 flex-col gap-3", className)}>
	{#if newer === 0}
		<p class="text-muted-foreground text-sm">{kitText("versions_none")}</p>
	{:else}
		<div class="flex flex-col gap-3 sm:flex-row">
			{@render choice(`${uid}-from`, kitText("version_from"), older, (number) => (from = number))}
			{@render choice(`${uid}-to`, kitText("version_to"), newer, (number) => (to = number))}
		</div>
		{#if ready}
			<TextDiff {label} before={ready.before} after={ready.after} {words} class={diffClass} />
		{:else if failed}
			<ErrorState message={kitText("version_read_failed")} onretry={() => load(older, newer)} />
		{:else}
			<LoadingState />
		{/if}
	{/if}
</div>
