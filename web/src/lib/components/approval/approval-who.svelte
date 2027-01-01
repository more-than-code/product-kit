<script lang="ts" module>
	import type { Verified } from "../verified-badge/index.js";

	/**
	 * Who a decision is for. `owner` names it: "Example, the public catalog", "Northwind", "Your
	 * Example account". For the whole product, `notFor` is required: the organization that is selected in
	 * the app, which the page then says it is not for, or `null` when the person is in none.
	 */
	type WhoFor =
		| { scope: "product"; owner: string; notFor: string | null }
		| {
				scope: "organization";
				owner: string;
				/** Set when the organization is verified: its badge shows after the name. */
				verified?: Verified | null;
				/** The small line under it, in place of "Organization". */
				note?: string;
		  }
		| {
				scope: "project" | "account";
				owner: string;
				/** The small line under it, in place of "Project"; an account has none. */
				note?: string;
		  };

	export type Who = WhoFor & {
		/** Who will see or get the result, in one sentence: "Everyone who uses Example can install this skill." */
		affects: string;
		/** The role that lets this person decide, never their role in the selected organization: "Example operator". */
		role: string;
		/** The signed-in name or e-mail; its line is left out when empty. */
		account: string;
	};
</script>

<script lang="ts">
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { VerifiedBadge } from "../verified-badge/index.js";
	import { getApprovalView } from "./view.svelte.js";

	/**
	 * The three lines above the buttons of every decision (README, "Approve pages"): who it is for, who it
	 * affects, and in what role the person decides. `ApprovalCard`, `ConsentCard` and `SaveCard` draw it from their
	 * `who`; the compact view sets the small print beside the name. Use it alone on a decision page with a form of its own.
	 */
	let { who, class: className }: { who: Who; class?: string } = $props();

	const view = getApprovalView();
	const note = $derived.by(() => {
		if (who.scope === "product") return who.notFor ? kitText("approval_not_for", { name: who.notFor }) : "";
		return who.note ?? (who.scope === "account" ? "" : kitText(who.scope === "project" ? "project" : "org_switch"));
	});
</script>

{#snippet line(label: string, text: string, strong: boolean, small: string, verified?: Verified | null, before = "")}
	<div class={cn("@xs:grid @xs:grid-cols-[8rem_minmax(0,1fr)] @xs:gap-x-4", view?.compact ? "py-1.5" : "py-3")}>
		<dt class={cn("text-muted-foreground", view?.compact && "text-xs leading-5 @xs:text-sm")}>{label}</dt>
		<dd class="min-w-0 wrap-anywhere">
			<span class={cn(strong && "font-semibold")}><bdi>{text}</bdi></span> <VerifiedBadge {verified} />
			{#if small && view?.compact}
				<span data-small class="text-muted-foreground"><span aria-hidden="true">{"· "}</span>{#if before}<span class="sr-only">{before}{" "}</span>{/if}{small}</span>
			{:else if small}
				<span data-small class="block text-xs text-muted-foreground">{before && `${before} `}{small}</span>
			{/if}
		</dd>
	</div>
{/snippet}

<div data-slot="approval-who" data-for={who.scope} class={cn("rounded-lg border bg-muted/50 text-sm", view?.compact ? "px-3" : "px-4", className)}>
	<dl class="@container divide-y divide-border">
		{@render line(kitText(view?.saving ? "save_for" : "approval_for"), who.owner, true, note, who.scope === "organization" ? who.verified : null)}
		{@render line(kitText("approval_affects"), who.affects, false, "")}
		{@render line(kitText(view?.saving ? "save_as" : "approval_as"), who.role, true, who.account, null, kitText("signed_in_as"))}
	</dl>
</div>
