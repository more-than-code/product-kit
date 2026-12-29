<script lang="ts" module>
	/** One labelled line about the server, in the product's words. */
	export type HostFact = {
		label: string;
		/** Leave it out, or `null`, when it is not known: the card then shows `missing`. */
		value?: string | null;
	};

	/** One size, such as CPU, RAM or disk. */
	export type HostSize = HostFact & {
		/** How much of it is in use, as a bar and in words. `percent` is `null` while there is no reading. */
		usage?: { percent: number | null; text: string };
	};
</script>

<script lang="ts">
	import Cloud from "@lucide/svelte/icons/cloud";
	import Server from "@lucide/svelte/icons/server";
	import type { Snippet } from "svelte";
	import type { HTMLAttributes } from "svelte/elements";
	import * as Card from "../card/index.js";
	import { Meter } from "../meter/index.js";

	/**
	 * What a server is, at a glance: who runs it and where, how big it is, how busy, then the rest.
	 * Every word is the product's and the card guesses nothing. Nothing in it is announced when a
	 * figure changes.
	 */
	let {
		title,
		level = 2,
		status,
		provider,
		location,
		region,
		name,
		noProvider,
		sizes,
		facts = [],
		missing,
		children,
		...rest
	}: Omit<HTMLAttributes<HTMLDivElement>, "title"> & {
		title: string;
		/** The title's heading level. */
		level?: 2 | 3;
		/** A badge at the right of the title, such as "online". */
		status?: Snippet;
		/** The cloud provider's name. Without one, `name` leads and `noProvider` stands under it. */
		provider?: string | null;
		/** Where it is: one text, or its parts in the order to read them (city, country). A part that repeats shows once. */
		location?: string | null | readonly (string | null | undefined)[];
		/** The provider's own code for the place, in brackets after it, or alone when the place has no name. */
		region?: string | null;
		/** What the machine is called. Shown only without a provider. */
		name?: string | null;
		/** The line under `name`: "Not at a known cloud provider". */
		noProvider: string;
		/** CPU, RAM and disk, side by side. */
		sizes: readonly HostSize[];
		/** The lines below: machine, processor, system. */
		facts?: readonly HostFact[];
		/** Stands in for any value that is not known: "Not reported". */
		missing: string;
		/** A note at the end of the card. */
		children?: Snippet;
	} = $props();

	const titleId = $props.id();

	const known = (value: string | null | undefined) => value?.trim() ?? "";

	const place = $derived.by(() => {
		const seen = new Set<string>();
		const parts = (Array.isArray(location) ? location : [location]).map(known).filter((part) => {
			const key = part.toLocaleLowerCase();
			return part && !seen.has(key) && seen.add(key);
		});
		const code = known(region);
		if (!parts.length) return code || missing;
		return code ? `${parts.join(", ")} (${code})` : parts.join(", ");
	});
	const cloud = $derived(known(provider));
	const Icon = $derived(cloud ? Cloud : Server);
</script>

{#snippet label(text: string)}
	<dt data-slot="host-card-label" class="text-xs hyphens-auto wrap-anywhere text-muted-foreground">{text}</dt>
{/snippet}

<Card.Root role="region" aria-labelledby={titleId} {...rest}>
	<Card.Header>
		<Card.Title id={titleId} role="heading" aria-level={level} class="min-w-0 wrap-anywhere text-muted-foreground">{title}</Card.Title>
		{#if status}<Card.Action>{@render status()}</Card.Action>{/if}
	</Card.Header>
	<Card.Content class="flex flex-col gap-4">
		<div data-slot="host-card-who" data-kind={cloud ? "cloud" : "server"} class="flex items-center gap-3">
			<Icon aria-hidden="true" class="size-8 shrink-0 text-primary" strokeWidth={1.75} />
			<div class="min-w-0">
				<p data-slot="host-card-name" class="text-lg leading-snug font-semibold wrap-anywhere">{cloud || known(name) || missing}</p>
				<p data-slot="host-card-place" class="wrap-anywhere text-muted-foreground">{cloud ? place : noProvider}</p>
			</div>
		</div>
		<dl data-slot="host-card-sizes" class="grid grid-cols-3 gap-x-4 gap-y-3">
			{#each sizes as size}
				<div class="min-w-0">
					{@render label(size.label)}
					<dd data-slot="host-card-value" class="text-base wrap-anywhere tabular-nums">{known(size.value) || missing}</dd>
					{#if size.usage}
						<dd class="mt-1.5"><Meter value={size.usage.percent} text={size.usage.text} /></dd>
					{/if}
				</div>
			{/each}
		</dl>
		{#if facts.length}
			<dl data-slot="host-card-facts" class="flex flex-col gap-3 border-t pt-4">
				{#each facts as fact}
					<div class="min-w-0">
						{@render label(fact.label)}
						<dd data-slot="host-card-value" class="text-base wrap-anywhere">{known(fact.value) || missing}</dd>
					</div>
				{/each}
			</dl>
		{/if}
		{#if children}<div data-slot="host-card-note" class="text-muted-foreground">{@render children()}</div>{/if}
	</Card.Content>
</Card.Root>
