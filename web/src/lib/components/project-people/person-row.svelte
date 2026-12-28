<script lang="ts">
	import type { Snippet } from "svelte";
	import { Avatar } from "../account-menu/index.js";
	import { Badge } from "../badge/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { personName, type Person } from "./people.js";

	/** One person in a list: picture, name, email when the answer has it, and what the list adds. */
	let {
		person,
		outside = false,
		note,
		error,
		children,
	}: {
		person: Person;
		outside?: boolean;
		/** A line under the name. */
		note?: string;
		/** What was refused in this row. */
		error?: string;
		/** The role and the row's controls. */
		children: Snippet;
	} = $props();
</script>

<li data-slot="person-row" class="flex min-h-11 min-w-0 items-center gap-3 px-4 py-3">
	<Avatar name={personName(person)} src={person.avatarUrl} class="size-8 text-sm" />
	<!-- The controls move under the name when less than 10 rem is left for it. -->
	<div class="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-2">
		<div class="min-w-0 flex-[1_1_10rem]">
			<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
				<span class="min-w-0 text-sm font-medium wrap-anywhere">{personName(person)}</span>
				{#if person.you}<Badge variant="outline">{kitText("user_you")}</Badge>{/if}
				{#if outside}<Badge variant="outline" tone="warning">{kitText("people_outside")}</Badge>{/if}
			</div>
			{#if person.name && person.email}<span class="text-muted-foreground block text-xs wrap-anywhere">{person.email}</span>{/if}
			{#if note}<span class="text-muted-foreground block text-xs wrap-anywhere">{note}</span>{/if}
			{#if error}<span role="alert" class="text-destructive block text-xs wrap-anywhere">{error}</span>{/if}
		</div>
		<div class="flex max-w-full flex-wrap items-center gap-2 text-sm">{@render children()}</div>
	</div>
</li>
