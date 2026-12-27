<script lang="ts">
	import { tick } from "svelte";
	import { Avatar, avatarSrc } from "../account-menu/index.js";
	import { Button } from "../button/index.js";
	import { Confirm } from "../confirm/index.js";
	import { Input } from "../input/index.js";
	import { Label } from "../label/index.js";
	import { Notice } from "../notice/index.js";
	import { createAttempt } from "../sign-in/attempt.svelte.js";
	import TextLink from "../sign-in/text-link.svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { cn } from "../../utils.js";
	import PictureDialog from "./picture-dialog.svelte";
	import { openPicture, PICTURE_TYPES } from "./picture-file.js";
	import { NAME_MAX, profileErrorText } from "./profile-error.js";

	/**
	 * A person's own profile (README, "A person's profile"): their picture, the name others see, and
	 * their email address, which is changed elsewhere.
	 *
	 * Each callback makes the product's call, rejects with the refusal (an `AccountRefusal`, or an error
	 * with the API's `code`) and then has the page read the person again, so that `name` and `picture`
	 * here and the account menu show what was saved.
	 */
	let {
		name,
		picture,
		email,
		methodsHref,
		onsavename,
		onsavepicture,
		onremovepicture,
		class: className,
	}: {
		name: string;
		/** The picture's address, as `AccountMenu` takes it. */
		picture?: string | null;
		email?: string;
		/** The page with `SignInMethodsCard`, where the address is changed. */
		methodsHref?: string;
		onsavename: (name: string) => Promise<unknown>;
		/** Sends a JPEG of 256 by 256 pixels, for `server/profile`'s `CheckPicture`. */
		onsavepicture: (picture: Blob) => Promise<unknown>;
		onremovepicture: () => Promise<unknown>;
		class?: string;
	} = $props();

	const uid = $props.id();

	// What is typed, until the page has a new name.
	let typed = $derived(name);
	const naming = createAttempt();
	let badName = $state(false);
	let nameSaved = $state(false);
	/** What is typed while a name is being saved: the page's new `name` does not take it away. */
	let typedLater: string | null = null;
	let nameField = $state<HTMLInputElement | null>(null);
	const wanted = $derived(typed.trim());
	const nameError = $derived(badName ? kitText("profile_error_name", { max: NAME_MAX }) : profileErrorText(naming));

	async function saveName(event: SubmitEvent) {
		event.preventDefault();
		if (naming.busy || wanted === name) return;
		naming.clear();
		badName = wanted === "" || wanted.length > NAME_MAX;
		if (!badName) {
			typedLater = null;
			const outcome = await naming.run(() => onsavename(wanted));
			if (outcome.ok) {
				nameSaved = typedLater === null;
				if (typedLater !== null) typed = typedLater;
				return;
			}
		}
		await tick(); // So the field names its error when it gets the focus.
		nameField?.focus();
	}

	const removing = createAttempt();
	let fileInput = $state<HTMLInputElement>();
	let opening = $state(false);
	let unreadable = $state(false);
	let opened = $state.raw<HTMLCanvasElement | null>(null);
	let placing = $state(false);
	let asking = $state(false);
	/** For a screen reader: the picture itself says it to everybody else. */
	let pictureNews = $state("");

	async function pick() {
		const file = fileInput?.files?.[0];
		if (fileInput) fileInput.value = ""; // the same file can be picked again
		if (!file || opening) return;
		opening = true;
		unreadable = false;
		pictureNews = "";
		try {
			opened = await openPicture(file);
			placing = true;
		} catch {
			unreadable = true;
		} finally {
			opening = false;
		}
	}

	async function remove() {
		const outcome = await removing.run(onremovepicture);
		if (!outcome.ok) return;
		asking = false;
		pictureNews = kitText("profile_picture_removed");
	}

	/** Safari never focuses a pressed button, and Remove goes with the picture. */
	function refocus(event: Event) {
		event.preventDefault();
		document.getElementById(`${uid}-change`)?.focus();
	}
</script>

<div data-slot="profile-card" class={cn("min-w-0 divide-y divide-border rounded-lg border border-border bg-card text-card-foreground", className)}>
	<div role="group" aria-labelledby="{uid}-picture" class="flex items-center gap-4 p-4">
		<Avatar {name} src={picture} class="size-16 text-2xl" />
		<div class="flex min-w-0 flex-1 flex-col gap-2">
			<p id="{uid}-picture" class="text-sm font-medium">{kitText("profile_picture")}</p>
			<div class="flex flex-wrap gap-2">
				<input bind:this={fileInput} type="file" accept={PICTURE_TYPES} hidden onchange={pick} />
				<Button
					id="{uid}-change"
					data-profile="change-picture"
					variant="outline"
					size="sm"
					class="aria-disabled:opacity-50"
					aria-disabled={opening || undefined}
					aria-busy={opening || undefined}
					onclick={() => !opening && fileInput?.click()}>{kitText("profile_picture_change")}</Button
				>
				{#if avatarSrc(picture)}
					<Button
						data-profile="remove-picture"
						variant="outline"
						size="sm"
						onclick={() => {
							removing.clear();
							pictureNews = "";
							asking = true;
						}}>{kitText("profile_picture_remove")}</Button
					>
				{/if}
			</div>
			{#if unreadable}<Notice tone="error" text={kitText("profile_error_open")} />{/if}
			<p role="status" class="sr-only">{pictureNews}</p>
		</div>
	</div>

	<!-- POST: sent before the page's script runs, the name does not end up in the address. -->
	<form method="POST" novalidate class="flex flex-col gap-1.5 p-4" onsubmit={saveName}>
		<Label for="{uid}-name">{kitText("profile_name")}</Label>
		<div class="flex gap-2">
			<Input
				bind:ref={nameField}
				bind:value={typed}
				id="{uid}-name"
				name="name"
				type="text"
				autocomplete="name"
				maxlength={NAME_MAX}
				class="max-sm:h-11"
				aria-invalid={nameError ? "true" : undefined}
				aria-describedby="{uid}-note"
				oninput={(event) => {
					if (naming.busy) typedLater = event.currentTarget.value;
					nameSaved = false;
					badName = false;
				}}
			/>
			<Button type="submit" class="aria-disabled:opacity-50" aria-disabled={naming.busy || wanted === name || undefined} aria-busy={naming.busy || undefined}>{kitText("profile_name_save")}</Button>
		</div>
		<!-- Always there, so a screen reader hears it change. -->
		<p id="{uid}-note" role="status" class={cn("text-xs text-muted-foreground wrap-anywhere", nameError && "text-destructive")}>
			{nameError || kitText(nameSaved ? "profile_name_saved" : "profile_name_hint")}
		</p>
	</form>

	{#if email}
		<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 p-4 text-sm">
			<div class="min-w-0">
				<p class="font-medium">{kitText("signin_email")}</p>
				<p class="text-muted-foreground wrap-anywhere">{email}</p>
			</div>
			{#if methodsHref}<TextLink href={methodsHref}>{kitText("profile_methods")}</TextLink>{/if}
		</div>
	{/if}
</div>

<!-- Anew for each picked picture: nothing of the last one stays, not its refusal nor a finger. -->
{#key opened}{#if opened}
	<PictureDialog bind:open={placing} picture={opened} onsave={onsavepicture} onsaved={() => (pictureNews = kitText("profile_picture_saved"))} onCloseAutoFocus={refocus} />
{/if}{/key}

<Confirm
	bind:open={asking}
	title={kitText("profile_remove_title")}
	message={kitText("profile_remove_message")}
	confirmLabel={kitText("profile_remove_confirm")}
	busy={removing.busy}
	onconfirm={remove}
	onCloseAutoFocus={refocus}
>
	{#snippet details()}
		{#if removing.error}<Notice tone="error" text={profileErrorText(removing)} />{/if}
	{/snippet}
</Confirm>
