<script lang="ts">
	import { untrack, type Snippet } from "svelte";
	import { SvelteSet } from "svelte/reactivity";
	import ArrowRight from "@lucide/svelte/icons/arrow-right";
	import Check from "@lucide/svelte/icons/check";
	import LoaderCircle from "@lucide/svelte/icons/loader-circle";
	import Minus from "@lucide/svelte/icons/minus";
	import X from "@lucide/svelte/icons/x";
	import { Button } from "../button/index.js";
	import * as Card from "../card/index.js";
	import { Checkbox } from "../checkbox/index.js";
	import { Notice } from "../notice/index.js";
	import VisibleText from "../text-diff/visible-text.svelte";
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import ApprovalLevel from "./approval-level.svelte";
	import ApprovalTouches from "./approval-touches.svelte";
	import ApprovalViewToggle from "./approval-view-toggle.svelte";
	import ApprovalWho, { type Who } from "./approval-who.svelte";
	import { sitePath } from "./href.js";
	import type { ApprovalImpact } from "./impact.js";
	import { inState, SAVE_TARGETS_MAX, saveResult, type SaveChange, type SaveTarget } from "./save.js";
	import { setApprovalView } from "./view.svelte.js";

	/**
	 * The card of a page that an agent tool's link opens, where a person saves one change the link proposes
	 * (README, "Save pages"). It is the approval page's form with Save in place of Approve: nothing waits
	 * on the server, so there is nothing to decline. The same change can go to several places, each with a
	 * tick and a result of its own.
	 *
	 * The values can't be changed here: what the person reads is what is saved, and `settings` leads to the
	 * page where they choose another. The link can come from anyone, so every text is shown as text, with
	 * hidden characters as their codes, and the card never says who made it.
	 *
	 * Checking the link, reading what is there now and saving stay in the product: it sets each target's
	 * `state`, and the card says how it went.
	 */
	let {
		title,
		headingId,
		level = 1,
		who,
		impact,
		changes,
		targets: given,
		children,
		fields,
		hint,
		status,
		error,
		busy = $bindable(false),
		saveLabel,
		settings,
		onsave,
		class: className,
	}: {
		/** What saving does, as an act: "Delete records after 30 days". */
		title: string;
		headingId?: string;
		level?: 1 | 2;
		/** Who it is for, who it affects and in what role the person saves. Shown while there is something to save. */
		who: Who;
		/** How serious it is and what it touches, from the product's own rule, never from the link. */
		impact: ApprovalImpact;
		/** The values that change, and no others. With several places `next` is for all of them. */
		changes: SaveChange[];
		/** Where it is saved: 1 to `SAVE_TARGETS_MAX` places, each `key` once: a repeat is left out. A single one is not listed: `who` names it. */
		targets: SaveTarget[];
		/** What saving does, such as `ApprovalEffects`. Shown while there is something to save. */
		children?: Snippet;
		/** What only the person may type, such as a password. Never fill it in from the link. Enter saves. */
		fields?: Snippet;
		/** One line above the button, such as that a passkey is asked. */
		hint?: string;
		/** How it went, in the product's words, in place of the kit's line. */
		status?: string;
		/** A save that could not be sent at all. One place that failed has its own `state` and `reason`. */
		error?: string;
		busy?: boolean;
		/** The button, such as "Save login"; a function gets the keys it would save. Trying again has the kit's words. */
		saveLabel?: string | ((keys: string[]) => string);
		/** The normal page with the same change filled in, to choose another value. A path on this site, else no link. */
		settings?: { href: string; label: string };
		/** The places to save: the ticked ones, and the ones that failed. */
		onsave: (keys: string[]) => void;
		class?: string;
	} = $props();

	const uid = $props.id();
	// A link can name a place twice, and two rows with one key would stop the page from drawing.
	const targets = $derived(given.filter((target, i) => given.findIndex((one) => one.key === target.key) === i));
	const several = $derived(targets.length > 1);
	const tooMany = $derived(targets.length > SAVE_TARGETS_MAX);
	const open = $derived(tooMany ? [] : inState(targets, "ready", "changed"));
	const failed = $derived(tooMany ? [] : inState(targets, "failed"));
	const savedCount = $derived(inState(targets, "saved").length);
	const saving = $derived(busy || inState(targets, "saving").length > 0);
	const waits = $derived(!tooMany && (open.length > 0 || failed.length > 0 || inState(targets, "saving").length > 0));
	const off = new SvelteSet<string>();
	const keys = $derived([...open.filter((target) => !several || !off.has(target.key)), ...failed].map((target) => target.key));

	let tried = $state(false);
	let pressed = $state.raw<{ button: HTMLElement | null; label: string } | null>(null);
	let heading: HTMLElement;
	let button = $state<HTMLElement | null>(null);

	// Once some are saved and only failed ones are left, the person has read the rest: the results come first.
	const full = $derived(waits && !(tried && savedCount > 0 && open.length === 0));
	const view = setApprovalView(() => ({ severity: impact.severity, waits: full, saving: true }));
	const settingsHref = $derived(sitePath(settings?.href));

	const label = $derived.by(() => {
		if (saving && pressed) return pressed.label; // the button keeps its words while it works
		if (failed.length && failed.length === keys.length)
			return several && failed.length === 1 ? kitText("save_retry", { name: failed[0]!.name }) : kitText("try_again");
		if (typeof saveLabel === "function") return saveLabel(keys);
		return saveLabel ?? (several ? kitText("save_count", { count: keys.length, total: targets.length }) : kitText("save"));
	});

	const result = $derived.by(() => {
		// The first save tells how it went when it is over; the rows show each one meanwhile.
		const found = saving && !tried ? null : saveResult(targets);
		if (status) return { tone: found?.tone ?? "info", text: status };
		if (!found) return null;
		const text = {
			done: () => kitText("save_done"),
			partly: () => kitText("save_partly", { count: savedCount, total: targets.length }),
			failed: () => kitText("save_failed"),
			same: () => kitText("save_same_all"),
			changed: () => kitText("save_changed_all"),
			none: () => kitText("save_none"),
			too_many: () => kitText("save_too_many", { max: SAVE_TARGETS_MAX }),
		}[found.text]();
		return { tone: found.tone, text };
	});

	function reason(target: SaveTarget): string | undefined {
		if (target.reason) return target.reason;
		if (target.state === "ready") return undefined;
		if (target.state === "saving") return kitText("save_saving");
		if (target.state === "saved") return kitText("save_done");
		if (target.state === "same") return kitText("save_same");
		if (target.state === "changed") return kitText("save_changed");
		if (target.state === "failed") return kitText("save_failed");
		return kitText("save_refused");
	}

	function save(event: SubmitEvent) {
		event.preventDefault();
		if (saving || !keys.length) return;
		pressed = { button, label };
		onsave(keys);
	}

	// As in ApprovalCard: a disabled or removed button drops the focus to the page. When the save is over it goes to
	// the heading, where the result stands, or back to the button when nothing was sent. Focus moved elsewhere stays.
	$effect(() => {
		void [targets.map((target) => target.state), error]; // the product's answer, also when it never says `busy`; the press alone is none
		const was = untrack(() => pressed);
		if (saving || !was) return;
		const active = document.activeElement;
		if (!active || active === document.body || active === was.button) (error && button ? button : heading).focus();
		pressed = null;
		tried = true;
	});
</script>

{#snippet now(value: string | null)}
	<VisibleText text={value === null ? kitText("save_unread") : kitText("save_now", { value })} />
{/snippet}

{#snippet place(target: SaveTarget, tick: boolean)}
	{#if tick}
		<Checkbox
			id="{uid}-place-{target.key}"
			checked={!off.has(target.key)}
			disabled={saving}
			onCheckedChange={(on) => void (on ? off.delete(target.key) : off.add(target.key))}
		/>
	{:else if target.state === "saving"}<LoaderCircle class="size-4 shrink-0 animate-spin text-muted-foreground motion-reduce:animate-none" aria-hidden="true" />
	{:else if target.state === "saved"}<Check class="size-4 shrink-0 text-success" aria-hidden="true" />
	{:else if target.state === "failed"}<X class="size-4 shrink-0 text-destructive" aria-hidden="true" />
	{:else}<Minus class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />{/if}
	{@const why = reason(target)}
	<span class="min-w-0 flex-1 wrap-anywhere">
		<span class="flex flex-wrap justify-between gap-x-3">
			<span class="min-w-0 font-medium"><bdi><VisibleText text={target.name} /></bdi></span>
			<!-- Not once it is saved: the value the product read before is the old one. -->
			{#if target.state !== "saved" && target.now !== undefined}<span class="min-w-0 text-muted-foreground">{@render now(target.now)}</span>{/if}
		</span>
		{#if why}<span data-reason class={cn("block", target.state === "failed" ? "text-destructive" : "text-muted-foreground")}><VisibleText text={why} /></span>{/if}
	</span>
{/snippet}

<!-- On a phone the button stays at the bottom, which it can't in a card that cuts off what is outside it. -->
<Card.Root data-slot="save-card" data-waits={waits} class={cn("w-full overflow-visible", className)}>
	<Card.Header>
		<Card.Title>
			<svelte:element
				this={level === 2 ? "h2" : "h1"}
				bind:this={heading}
				tabindex="-1"
				id={headingId ?? `${uid}-title`}
				class={cn("min-w-0 wrap-anywhere outline-none", level === 2 ? "text-base font-semibold" : cn("font-bold", view.compact || !full ? "text-[1.375rem] leading-7" : "text-2xl"))}
				><VisibleText text={title} /></svelte:element
			>
		</Card.Title>
	</Card.Header>
	<Card.Content class={cn("flex flex-col max-sm:[&_button]:scroll-mb-20 max-sm:[&_input]:scroll-mb-20", view.compact || !full ? "gap-3" : "gap-4")}>
		<!-- One line that is always there is announced in every screen reader; the notice shows the same words. -->
		<p data-slot="save-result" role="status" class="sr-only"><VisibleText text={result?.text ?? ""} /></p>
		{#if result}<div aria-hidden="true"><Notice tone={result.tone}><VisibleText text={result.text} /></Notice></div>{/if}
		{#if full}
			<ApprovalLevel {impact} />
			<ApprovalWho {who} />
			<ApprovalTouches {impact} />
		{/if}
		<div data-slot="save-changes" class="overflow-hidden rounded-lg border text-sm">
			<dl class={cn("divide-y divide-border", several && "bg-muted/50")}>
				{#each changes as change, i (i)}
					<div data-change={change.key} class="px-3 py-2 wrap-anywhere">
						{#if several}
							<dt class="inline text-muted-foreground"><VisibleText text={kitText("approval_label", { name: change.label })} /></dt>
							<dd class="inline font-semibold"><VisibleText text={change.next} /></dd>
						{:else}
							<dt class="text-xs leading-5 text-muted-foreground"><VisibleText text={change.label} /></dt>
							<dd class="flex flex-wrap items-center gap-x-2">
								{#if savedCount === 0 && change.now !== undefined}
									<span class="min-w-0 text-muted-foreground">{@render now(change.now)}</span>
									<ArrowRight class="size-3.5 shrink-0 text-muted-foreground rtl:-scale-x-100" aria-hidden="true" />
								{/if}
								<span class="min-w-0 font-semibold"><span class="sr-only">{kitText("save_new")}{" "}</span><VisibleText text={change.next} /></span>
							</dd>
						{/if}
					</div>
				{/each}
			</dl>
			{#if several && !tooMany}
				<ul class="divide-y divide-border border-t">
					{#each targets as target (target.key)}
						{@const tick = target.state === "ready" || target.state === "changed"}
						<li data-target={target.key} data-state={target.state}>
							{#if tick}
								<label for="{uid}-place-{target.key}" class={cn("flex min-h-11 items-center gap-3 px-3 py-1.5", !saving && "cursor-pointer hover:bg-muted/50")}>{@render place(target, true)}</label>
							{:else}
								<div class="flex min-h-11 items-center gap-3 px-3 py-1.5">{@render place(target, false)}</div>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</div>
		{#if !several && targets[0]?.reason}<p data-reason class="text-sm wrap-anywhere"><VisibleText text={targets[0].reason} /></p>{/if}
		{#if full}
			{@render children?.()}
			<ApprovalViewToggle {view} />
		{/if}
		{#if waits}
			<form class="contents" onsubmit={save}>
				{@render fields?.()}
				{#if hint}<p id="{uid}-hint" data-slot="save-hint" class="-mb-1 text-xs text-muted-foreground wrap-anywhere"><VisibleText text={hint} /></p>{/if}
				<div data-decision class="flex flex-col gap-3 max-sm:sticky max-sm:bottom-0 max-sm:z-10 max-sm:-mx-(--card-spacing) max-sm:-mb-(--card-spacing) max-sm:rounded-b-xl max-sm:bg-card max-sm:px-(--card-spacing) max-sm:pt-2 max-sm:pb-[max(var(--card-spacing),env(safe-area-inset-bottom))]">
					{#if error}<Notice tone="error"><VisibleText text={error} /></Notice>{/if}
					<Button
						bind:ref={button}
						type="submit"
						data-approval="save"
						disabled={saving || !keys.length}
						aria-busy={saving}
						aria-describedby={hint ? `${uid}-hint` : undefined}
						class="h-auto min-h-8 whitespace-normal wrap-anywhere sm:self-start"><VisibleText text={label} /></Button
					>
				</div>
			</form>
		{/if}
	</Card.Content>
</Card.Root>
{#if settings && settingsHref}
	<p class="text-sm"><a data-slot="save-settings" href={settingsHref} class="inline-flex min-h-11 items-center underline underline-offset-3"><VisibleText text={settings.label} /></a></p>
{/if}
