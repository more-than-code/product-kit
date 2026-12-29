<script lang="ts">
	import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
	import Check from "@lucide/svelte/icons/check";
	import { tick } from "svelte";
	import { cn } from "../../utils.js";
	import { Badge } from "../badge/index.js";
	import { Button } from "../button/index.js";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { Input } from "../input/index.js";
	import * as InputGroup from "../input-group/index.js";
	import { NativeSelect } from "../native-select/index.js";
	import { Notice } from "../notice/index.js";
	import { Switch } from "../switch/index.js";
	import {
		check, DOLLARS, errorSentence, fieldText, lengthParts, raises, readRefusal, savedDate, settingText, UNITS,
		type ServerSetting, type ServerSettingChange, type ServerSettingGroup, type ServerSettingWords,
	} from "./setting.js";

	/**
	 * The settings of one section of a product's Server settings, on that section's own page: the value that
	 * counts, where it comes from, and what would count without it. Nothing is saved until Save, which lists
	 * every change first. What only the server can change stands last, and secrets show only whether they are set.
	 *
	 * `settings` is the answer of `server/settings` for the section. `onsave` sends the changes and puts the new
	 * answer into `settings` before it resolves. It throws the server's refusal, which is shown at the
	 * fields it names, or returns false when the person stopped (a passkey prompt closed): the changes stay.
	 */
	let {
		settings,
		words,
		groups = [],
		onsave,
		onreload,
		note,
		dirty = $bindable(false),
		class: className,
	}: {
		settings: readonly ServerSetting[];
		/** The product's words by key. A setting without words shows its key. */
		words: Readonly<Record<string, ServerSettingWords>>;
		/** What stands together, in order. A setting in no group still shows, after them. */
		groups?: readonly ServerSettingGroup[];
		onsave: (changes: ServerSettingChange[]) => Promise<boolean | void>;
		/** Reads `settings` again, for when someone else saved in the meantime. */
		onreload?: () => Promise<void> | void;
		/** A line at the Save button, such as "Asks for your passkey once". */
		note?: string;
		/** Whether there are changes not saved, for the page to ask before it is left. */
		dirty?: boolean;
		class?: string;
	} = $props();

	const uid = $props.id();
	/** Where a variable's name goes in a sentence, to be shown as code. */
	const MARK = "\u0000";

	// What was typed or chosen and not saved, by key; null asks for the next value in the order.
	let drafts = $state<Record<string, string | null>>({});
	// A wrong value is said once the person has left the field, not while they type.
	let left = $state<Record<string, boolean>>({});
	let refused = $state<Record<string, string>>({});
	let saving = $state(false);
	let failure = $state<{ text: string; changed: boolean } | null>(null);
	let done = $state("");
	let form = $state<HTMLFormElement | null>(null);
	let bar = $state<HTMLElement | null>(null);
	let doneLine = $state<HTMLElement | null>(null);

	const wordsOf = (key: string): ServerSettingWords => words[key] ?? { label: key };
	const fieldId = (key: string) => `${uid}-${key}`;
	const next = (setting: ServerSetting) => setting.server ?? setting.default;

	const rows = $derived(
		new Map(
			settings.map((setting) => {
				const draft = drafts[setting.key];
				const read = draft === undefined ? { value: setting.value } : draft === null ? { value: next(setting) } : check(setting, draft);
				// The value as it is now is no change, also when it was typed.
				const changed = draft === null ? setting.saved !== undefined : draft !== undefined && read.value !== setting.value && !(draft.trim() === "" && setting.value === "");
				return [setting.key, { setting, words: wordsOf(setting.key), draft, value: read.value, code: read.code, changed }] as const;
			})
		)
	);
	type Row = NonNullable<ReturnType<typeof rows.get>>;

	const changed = $derived([...rows.values()].filter((row) => row.changed));
	const sections = $derived.by(() => {
		const serverOnly = (row: Row) => row.setting.order === "server_only" || row.setting.kind === "secret";
		const all = [...rows.values()];
		const named = new Set(groups.flatMap((group) => group.keys));
		return [
			...groups.map((group) => ({ ...group, rows: group.keys.flatMap((key) => rows.get(key) ?? []).filter((row) => !serverOnly(row)) })),
			{ title: kitText("server_setting_others"), description: undefined, rows: all.filter((row) => !serverOnly(row) && !named.has(row.setting.key)) },
			{ title: kitText("server_setting_server_only"), description: undefined, rows: all.filter(serverOnly) },
		].filter((section) => section.rows.length > 0);
	});

	$effect(() => {
		dirty = changed.length > 0;
	});

	function edit(key: string, value: string | null) {
		drafts[key] = value;
		delete refused[key];
		failure = null;
		done = "";
	}

	/** Puts the focus on something that stays, when the button that was pressed goes. */
	async function focusOn(find: () => HTMLElement | null | undefined) {
		await tick();
		(find() ?? form)?.focus({ preventScroll: true });
	}

	function reset(key: string) {
		edit(key, null);
		// A locked setting has no field.
		void focusOn(() => document.getElementById(fieldId(key)) ?? bar);
	}

	function discard() {
		drafts = {};
		left = {};
		refused = {};
		failure = null;
	}

	function errorOf(row: Row): string | undefined {
		const code = refused[row.setting.key] ?? (left[row.setting.key] && row.changed ? row.code : undefined);
		return code && errorSentence(row.setting, row.words, code);
	}

	function hintOf(row: Row): string | undefined {
		if (typeof row.words.hint !== "function") return row.words.hint;
		return row.value === undefined ? undefined : row.words.hint(row.value);
	}

	function effectOf(row: Row): string {
		return row.setting.effect ? (row.words.effect ?? kitText(`server_setting_effect_${row.setting.effect}`)) : "";
	}

	const show = (row: Row, value: string) => settingText(row.setting, row.words, value);

	async function toFirstError() {
		await tick();
		form?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (saving || changed.length === 0) return;
		const wrong = changed.filter((row) => row.code);
		if (wrong.length > 0) {
			for (const row of wrong) left[row.setting.key] = true;
			return toFirstError();
		}
		const now = changed.every((row) => !row.setting.effect);
		saving = true;
		failure = null;
		refused = {};
		try {
			const answer = await onsave(
				changed.map(({ setting, draft, value }) => ({ key: setting.key, value: draft === null ? null : value!, was: setting.saved ?? null }))
			);
			if (answer === false) return void focusOn(() => bar);
			discard();
			done = kitText(now ? "server_setting_saved_now" : "server_setting_saved_done");
			void focusOn(() => doneLine);
		} catch (error) {
			const { fields, changed: elsewhere } = readRefusal(error);
			const known = fields.filter(({ key }) => rows.has(key));
			refused = Object.fromEntries(known.map(({ key, code }) => [key, code]));
			if (elsewhere) failure = { text: kitText("server_setting_changed"), changed: true };
			else if (known.length === 0) failure = { text: kitText("server_setting_save_failed"), changed: false };
			if (failure) void focusOn(() => bar);
			else void toFirstError();
		} finally {
			saving = false;
		}
	}

	async function reload() {
		await onreload?.();
		failure = null;
		void focusOn(() => bar);
	}
</script>

{#snippet named(text: string, name: string | undefined)}
	{@const [before, after = ""] = text.split(MARK)}{before}{#if name && text.includes(MARK)}<code class="text-foreground wrap-anywhere">{name}</code>{/if}{after}
{/snippet}

{#snippet source(row: Row)}
	{@const { setting } = row}
	{#if row.changed}
		{kitText("server_setting_not_saved")} {effectOf(row)}
	{:else if setting.kind === "secret"}
		{@render named(kitText(setting.set ? "server_setting_secret" : "server_setting_secret_none", { name: MARK }), setting.env)}
	{:else if setting.source === "saved"}
		{setting.server === undefined
			? kitText("server_setting_saved", { date: savedDate(setting) })
			: kitText("server_setting_saved_over", { date: savedDate(setting), value: show(row, setting.server) })}
	{:else if setting.source === "server"}
		{@render named(kitText(setting.order === "server_wins" ? "server_setting_server_wins" : "server_setting_server", { name: MARK }), setting.env)}
	{:else if setting.env && !setting.editable}
		{@render named(kitText("server_setting_default_env", { name: MARK }), setting.env)}
	{:else}
		{kitText("server_setting_default")}
	{/if}
	{#if setting.inUse !== undefined && !row.changed}
		<span class="text-warning block">{kitText("server_setting_in_use", { value: show(row, setting.inUse) })} {effectOf(row)}</span>
	{/if}
	{#if setting.problem && setting.saved !== undefined && !row.changed}
		<span class="text-warning block">
			{kitText(setting.problem === "invalid" ? "server_setting_saved_unusable" : "server_setting_saved_unused", { value: show(row, setting.saved) })}
		</span>
	{/if}
{/snippet}

{#snippet control(row: Row, error: string | undefined, hint: string | undefined)}
	{@const { setting, draft } = row}
	{@const key = setting.key}
	{@const id = fieldId(key)}
	{@const text = draft ?? fieldText(setting, draft === undefined ? setting.value : next(setting))}
	{@const aria = {
		"aria-invalid": error ? (true as const) : undefined,
		"aria-describedby": [hint && `${id}-hint`, error && `${id}-error`, `${id}-source`].filter(Boolean).join(" "),
	}}
	{@const leave = () => (left[key] = true)}
	{#if setting.kind === "switch"}
		<Switch {id} checked={text === "on"} disabled={saving} onCheckedChange={(on) => edit(key, on ? "on" : "off")} {...aria} />
	{:else if setting.kind === "choice"}
		<NativeSelect {id} class="max-w-full" value={text} disabled={saving} onchange={(event) => edit(key, event.currentTarget.value)} {...aria}>
			{#each setting.choices ?? [] as choice (choice)}<option value={choice}>{show(row, choice)}</option>{/each}
		</NativeSelect>
	{:else if setting.kind === "duration"}
		{@const { amount, unit } = lengthParts(text)}
		{@const shown = text === "" ? lengthParts(setting.min ?? "").unit : unit}
		<Input
			{id} class="w-24 text-right tabular-nums max-sm:h-11" inputmode="numeric" autocomplete="off" disabled={saving} value={amount}
			placeholder={setting.optional ? kitText("server_setting_no_limit") : undefined}
			oninput={(event) => edit(key, `${event.currentTarget.value.trim()}${shown}`)} onblur={leave} {...aria}
		/>
		<NativeSelect
			aria-label={kitText("server_setting_unit", { name: row.words.label })} value={shown} disabled={saving}
			onchange={(event) => edit(key, `${amount}${event.currentTarget.value}`)}
		>
			{#each UNITS as one (one)}<option value={one}>{kitText(`server_setting_unit_${one}`)}</option>{/each}
		</NativeSelect>
	{:else if setting.kind === "text"}
		<Input {id} class="w-60 max-w-full max-sm:h-11" autocomplete="off" disabled={saving} value={text} oninput={(event) => edit(key, event.currentTarget.value)} onblur={leave} {...aria} />
	{:else}
		<InputGroup.Root class="w-36">
			{#if setting.kind === "usd"}<InputGroup.Addon><InputGroup.Text>{DOLLARS}</InputGroup.Text></InputGroup.Addon>{/if}
			<InputGroup.Input
				{id} class="text-right tabular-nums" inputmode={setting.kind === "usd" ? "decimal" : "numeric"} autocomplete="off" disabled={saving} value={text}
				placeholder={setting.optional ? kitText("server_setting_no_limit") : undefined}
				oninput={(event) => edit(key, event.currentTarget.value)} onblur={leave} {...aria}
			/>
		</InputGroup.Root>
	{/if}
{/snippet}

{#snippet line(row: Row)}
	{@const { setting } = row}
	{@const id = fieldId(setting.key)}
	{@const error = errorOf(row)}
	{@const hint = hintOf(row)}
	<div data-slot="server-setting" data-key={setting.key} data-source={setting.source} data-changed={row.changed || undefined} class="min-w-0 px-4 py-3">
		<div class="flex flex-wrap items-center gap-x-3 gap-y-2">
			<div class="min-w-0 flex-[1_1_10rem]">
				{#if setting.editable}
					<label for={id} class="block text-sm wrap-anywhere">{row.words.label}</label>
				{:else}
					<span class="block text-sm wrap-anywhere">{row.words.label}</span>
				{/if}
				{#if hint}<span id="{id}-hint" class="text-muted-foreground block text-xs wrap-anywhere">{hint}</span>{/if}
			</div>
			<div class="flex max-w-full items-center gap-2">
				{#if setting.editable}
					{@render control(row, error, hint)}
				{:else if setting.kind === "secret"}
					<Badge tone={setting.set ? "success" : "neutral"}>{#if setting.set}<Check aria-hidden="true" />{/if}{settingText(setting)}</Badge>
				{:else}
					<span data-slot="server-setting-value" class="text-sm font-medium wrap-anywhere">{settingText(setting, row.words)}</span>
				{/if}
			</div>
		</div>
		{#if error}<p id="{id}-error" role="alert" class="text-destructive mt-1 text-xs wrap-anywhere">{error}</p>{/if}
		<div class="text-muted-foreground mt-1 flex flex-wrap items-center gap-x-3 text-xs">
			<div id="{id}-source" data-slot="server-setting-source" class="min-w-0 wrap-anywhere">{@render source(row)}</div>
			{#if setting.saved !== undefined && row.draft !== null}
				<Button variant="link" size="sm" class="h-auto min-w-0 px-0 text-xs whitespace-normal" disabled={saving} onclick={() => reset(setting.key)}>
					{setting.problem
						? kitText("server_setting_remove")
						: kitText(setting.server === undefined ? "server_setting_use_default" : "server_setting_use_server", { value: show(row, next(setting)) })}
				</Button>
			{/if}
		</div>
	</div>
{/snippet}

<form bind:this={form} tabindex="-1" data-slot="server-settings" class={cn("min-w-0 space-y-6 outline-none", className)} novalidate onsubmit={save}>
	{#each sections as section, i (i)}
		<section aria-labelledby="{uid}-group-{i}">
			<h2 id="{uid}-group-{i}" class="text-foreground px-1 text-sm font-medium">{section.title}</h2>
			{#if section.description}<p class="text-muted-foreground px-1 text-xs">{section.description}</p>{/if}
			<div class="border-border bg-card text-card-foreground divide-border mt-2 divide-y rounded-lg border">
				{#each section.rows as row (row.setting.key)}{@render line(row)}{/each}
			</div>
		</section>
	{/each}
	{#if changed.length > 0}
		<div bind:this={bar} tabindex="-1" data-slot="server-settings-save" role="group" aria-label={kitText("server_setting_unsaved")} class="outline-none border-border bg-card text-card-foreground sticky bottom-2 z-10 space-y-3 rounded-lg border p-4 shadow-lg">
			<ul class="max-h-40 space-y-1 overflow-y-auto text-sm">
				{#each changed as row (row.setting.key)}
					{#if row.value !== undefined}
						<li class="wrap-anywhere">
							{#if row.draft === null && row.setting.problem}
								<!-- It did not count, so what counts stays the same. -->
								{row.words.label}: {kitText("server_setting_removed", { value: show(row, row.setting.saved ?? "") })}
							{:else}
								{row.words.label}: {show(row, row.setting.value)} <span aria-hidden="true">→</span>
								<strong class="font-medium">{show(row, row.value)}</strong>
							{/if}
							{#if row.draft === null && !row.setting.problem}({kitText(row.setting.server === undefined ? "server_setting_from_default" : "server_setting_from_server")}){/if}
							{#if raises(row.setting, row.words, row.setting.value, row.value)}
								<Badge variant="outline" tone="warning"><TriangleAlert aria-hidden="true" />{kitText("server_setting_raises")}</Badge>
							{/if}
						</li>
					{:else if errorOf(row)}
						<li class="text-destructive wrap-anywhere">{row.words.label}: {errorOf(row)}</li>
					{/if}
				{/each}
			</ul>
			{#if failure}
				<Notice tone="error">
					{failure.text}
					{#if failure.changed && onreload}<Button variant="link" size="sm" class="h-auto px-0" onclick={reload}>{kitText("server_setting_new_values")}</Button>{/if}
				</Notice>
			{/if}
			<div class="flex flex-wrap items-center gap-2">
				<Button type="submit" disabled={saving}>
					{changed.length === 1 ? kitText("server_setting_save") : kitText("server_setting_save_count", { count: changed.length })}
				</Button>
				<Button
					variant="outline" disabled={saving}
					onclick={() => {
						discard();
						void focusOn(() => form);
					}}
				>{kitText("server_setting_discard")}</Button>
				{#if note}<span class="text-muted-foreground text-xs">{note}</span>{/if}
			</div>
		</div>
	{:else if done}
		<!-- Where the bar was, so it is in view. -->
		<div bind:this={doneLine} tabindex="-1" class="sticky bottom-2 z-10 rounded-lg shadow-lg outline-none"><Notice tone="success" text={done} /></div>
	{/if}
</form>
