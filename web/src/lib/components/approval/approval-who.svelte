<script lang="ts" module>
	import type { Verified } from "../verified-badge/index.js";

	/**
	 * Who a decision is for. `owner` names it: "Skill Forge, the public catalog", "More Than Code", "Your
	 * Briefed account". For the whole product, `notFor` is required: the organization that is selected in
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
		/** Who will see or get the result, in one sentence: "Everyone who uses Skill Forge can install this skill." */
		affects: string;
		/** The role that lets this person decide, never their role in the selected organization: "Skill Forge operator". */
		role: string;
		/** The signed-in name or e-mail; its line is left out when empty. */
		account: string;
	};
</script>

<script lang="ts">
	import { cn } from "../../utils.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { VerifiedBadge } from "../verified-badge/index.js";

	/**
	 * The three lines above the buttons of every decision (README, "Approve pages"): who it is for, who it
	 * affects, and in what role the person decides. `ApprovalCard` and `ConsentCard` draw it from their
	 * `who`; use it alone on a decision page with a form of its own.
	 */
	let { who, class: className }: { who: Who; class?: string } = $props();

	const note = $derived.by(() => {
		if (who.scope === "product") return who.notFor ? kitText("approval_not_for", { name: who.notFor }) : "";
		return who.note ?? (who.scope === "account" ? "" : kitText(who.scope === "project" ? "project" : "org_switch"));
	});
</script>

{#snippet line(label: string, text: string, strong: boolean, small: string, verified?: Verified | null)}
	<div class="py-3 @xs:grid @xs:grid-cols-[8rem_minmax(0,1fr)] @xs:gap-x-4">
		<dt class="text-muted-foreground">{label}</dt>
		<dd class="min-w-0 wrap-anywhere">
			<span class={cn(strong && "font-semibold")}>{text}</span> <VerifiedBadge {verified} />
			{#if small}<span class="block text-xs text-muted-foreground">{small}</span>{/if}
		</dd>
	</div>
{/snippet}

<div data-slot="approval-who" data-for={who.scope} class={cn("rounded-lg border bg-muted/50 px-4 text-sm", className)}>
	<dl class="@container divide-y divide-border">
		{@render line(kitText("approval_for"), who.owner, true, note, who.scope === "organization" ? who.verified : null)}
		{@render line(kitText("approval_affects"), who.affects, false, "")}
		{@render line(kitText("approval_as"), who.role, true, who.account && `${kitText("signed_in_as")} ${who.account}`)}
	</dl>
</div>
