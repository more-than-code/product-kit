<script lang="ts">
	import type { HTMLAttributes } from "svelte/elements";
	import { BarList, type BarListItem } from "../bar-list/index.js";
	import * as Card from "../card/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { capital, limitAmount, limitTime, type LimitUse } from "./limits.js";

	/**
	 * How much a person has used of what they may have, one bar for each limit: amber from 80 %, red when
	 * full, with what helps under it then. Shows what `server/limits` answers. With no limits it shows
	 * nothing. For the person themselves, or for operators about the server: the numbers of an
	 * organization's owner are for nobody else in it.
	 */
	let {
		limits,
		title,
		description,
		words,
		format = limitAmount,
		formatTime = limitTime,
		...rest
	}: Omit<HTMLAttributes<HTMLDivElement>, "title" | "children"> & {
		limits: readonly LimitUse[];
		/** "Use and limits" when left out. */
		title?: string;
		description?: string;
		/** The name and the help of a limit in the page's language. One it has no words for shows the server's own. */
		words?: (limit: string) => { what?: string; help?: string } | undefined;
		/** `used` and `max` as people read them. */
		format?: (value: number, use: LimitUse) => string;
		/** When a daily limit starts again. */
		formatTime?: (iso: string) => string;
	} = $props();

	const titleId = $props.id();

	function row(use: LimitUse): BarListItem {
		const own = words?.(use.limit);
		const used = format(use.used, use);
		const item: BarListItem = { name: capital(own?.what ?? use.what), value: kitText("limits_no_max", { used }) };
		if (use.max === null) return item;
		item.value = kitText("count_of_total", { count: used, total: format(use.max, use) });
		item.amount = use.percent;
		if (use.level === "near" || use.level === "full") {
			item.tone = use.level === "full" ? "error" : "warning";
			item.tag = kitText(use.level === "full" ? "limits_full" : "limits_near");
			item.note = capital(own?.help ?? use.help);
		}
		if (use.resetsAt) {
			const again = kitText("limits_resets", { time: formatTime(use.resetsAt) });
			item.note = item.note ? `${item.note} · ${again}` : again;
		}
		return item;
	}
</script>

{#if limits.length}
	<Card.Root role="region" aria-labelledby={titleId} {...rest}>
		<Card.Header>
			<Card.Title id={titleId} role="heading" aria-level={2}>{title ?? kitText("limits_title")}</Card.Title>
			{#if description}<Card.Description>{description}</Card.Description>{/if}
		</Card.Header>
		<Card.Content>
			<BarList items={limits.map(row)} max={100} aria-labelledby={titleId} />
		</Card.Content>
	</Card.Root>
{/if}
