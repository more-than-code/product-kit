<script lang="ts">
	import { onMount } from "svelte";
	import { Button } from "../button/index.js";
	import { Notice } from "../notice/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { orgText, type SwitchOrg } from "../org-switch/org-text.js";
	import { createAttempt } from "../sign-in/attempt.svelte.js";
	import Field from "../sign-in/field.svelte";
	import { cn } from "../../utils.js";
	import { dayAndTime, type DeletionPlan } from "./deletion.js";

	/**
	 * The content of the page Settings' "Delete account" row opens: what goes and when, what stands in
	 * the way, and a typed confirmation. Once it is asked for, the session is gone and the date shows
	 * here, so nothing on the page may send the person to sign in by itself. Lifted from Tutored.
	 */
	let {
		days,
		what,
		confirm,
		plan,
		orgHref,
		ondelete,
		formatDate = dayAndTime,
		class: className,
	}: {
		/** How long the account can still be kept: `standing.Config.Wait`. */
		days: number;
		/** What is deleted, in the product's words, one line each. */
		what: string[];
		/** What the person types: their password, or the account's name (a login, an address). */
		confirm: "password" | { name: string };
		/** Asks the API what happens to the organizations. Leave it out where the product has none. */
		plan?: () => Promise<DeletionPlan>;
		/** The page where an organization's people are changed. */
		orgHref?: (org: SwitchOrg) => string;
		/** Asks for the deletion with what was typed, and answers its date. A refusal is thrown (`postAccount`). */
		ondelete: (typed: string) => Promise<{ deletion_at: string }>;
		/** The date and time in the person's own format. */
		formatDate?: (iso: string) => string;
		class?: string;
	} = $props();

	const attempt = createAttempt();
	const checking = createAttempt();
	let seen = $state.raw<DeletionPlan | null>(null);
	let typed = $state("");
	let shown = $state(false);
	let mismatch = $state(false);
	let field = $state<HTMLInputElement | null>(null);
	let due = $state("");
	let result = $state<HTMLElement | null>(null);

	const blocking = $derived(seen?.need_owner ?? []);
	const ready = $derived(!plan || (!!seen && !blocking.length));
	const wrong = $derived(attempt.code === "wrong_password");

	async function check() {
		if (!plan || checking.busy) return;
		const outcome = await checking.run(plan);
		if (outcome.ok) seen = outcome.value;
	}
	onMount(check);

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (attempt.busy) return;
		attempt.clear();
		mismatch = confirm !== "password" && typed.trim().toLowerCase() !== confirm.name.toLowerCase();
		shown = false;
		if (mismatch || !typed) return field?.focus();
		const outcome = await attempt.run(() => ondelete(typed));
		if (outcome.ok) {
			typed = "";
			due = outcome.value.deletion_at;
		} else if (outcome.code === "organizations_need_owner" && plan) {
			// Someone joined since the page opened: show who is in the way now.
			attempt.clear();
			await check();
		} else field?.focus();
	}

	$effect(() => result?.focus());
</script>

{#snippet list(lines: string[])}
	<ul class="text-muted-foreground list-disc space-y-1 ps-5">
		{#each lines as line, i (i)}<li class="wrap-anywhere">{line}</li>{/each}
	</ul>
{/snippet}

<div data-slot="delete-account" class={cn("flex max-w-md flex-col gap-6 text-sm", className)}>
	{#if due}
		<div data-slot="deletion-scheduled" class="flex flex-col gap-2">
			<h2 bind:this={result} tabindex="-1" class="text-lg font-semibold outline-none">{kitText("deletion_scheduled_title", { date: formatDate(due) })}</h2>
			<p class="text-muted-foreground">{kitText("deletion_scheduled_lead")}</p>
		</div>
	{:else}
		<p>{kitText(days === 1 ? "deletion_lead_one" : "deletion_lead_other", { count: days })}</p>
		<section class="flex flex-col gap-2">
			<h2 class="font-medium">{kitText("deletion_what")}</h2>
			{@render list(what)}
			{#if seen?.goes.length}
				<p>{kitText("deletion_goes")}</p>
				{@render list(seen.goes.map(orgText))}
			{/if}
		</section>
		<section class="flex flex-col gap-2">
			<h2 class="font-medium">{kitText("deletion_now")}</h2>
			{@render list([kitText("deletion_now_devices"), kitText("deletion_now_agents")])}
		</section>

		{#if ready}
			{#if attempt.error && !wrong}<Notice tone="error" text={attempt.error} />{/if}
			<form method="POST" novalidate class="flex flex-col gap-4" onsubmit={submit}>
				{#if confirm === "password"}
					<Field type="password" name="password" label={kitText("deletion_confirm_password")} autocomplete="current-password" bind:value={typed} bind:shown bind:ref={field} error={wrong ? attempt.error : ""} />
				{:else}
					<Field type="text" name="confirm" label={kitText("deletion_confirm", { name: confirm.name })} autocomplete="off" bind:value={typed} bind:ref={field} error={mismatch ? kitText("deletion_mismatch") : ""} />
				{/if}
				<Button type="submit" variant="destructive" size="lg" class="aria-disabled:opacity-50" disabled={!typed.trim()} aria-disabled={attempt.busy || undefined} aria-busy={attempt.busy || undefined}>
					{kitText("deletion_submit")}
				</Button>
			</form>
		{:else}
			{#if checking.error}
				<Notice tone="error" text={checking.error} />
			{:else if blocking.length}
				<Notice tone="warning">
					{kitText("deletion_need_owner")}
					<ul data-slot="deletion-blocked" class="mt-1 list-disc space-y-1 ps-5">
						{#each blocking as org (org.id)}
							{@const text = kitText(org.personal ? "deletion_need_personal" : "deletion_need_give", { org: orgText(org) })}
							<li>{#if orgHref}<a href={orgHref(org)} class="underline underline-offset-4">{text}</a>{:else}{text}{/if}</li>
						{/each}
					</ul>
				</Notice>
			{:else}
				<p role="status" class="text-muted-foreground">{kitText("deletion_checking")}</p>
			{/if}
			{#if checking.error || blocking.length}
				<Button variant="outline" class="self-start aria-disabled:opacity-50" aria-disabled={checking.busy || undefined} onclick={check}>{kitText("deletion_check")}</Button>
			{/if}
		{/if}
	{/if}
</div>
