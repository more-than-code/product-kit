<script lang="ts">
	import Monitor from "@lucide/svelte/icons/monitor";
	import Moon from "@lucide/svelte/icons/moon";
	import Sun from "@lucide/svelte/icons/sun";
	import type { Component } from "svelte";
	import * as ToggleGroup from "../toggle-group/index.js";
	import * as Tooltip from "../tooltip/index.js";
	import type { Theme } from "./theme.svelte.js";
	import type { ThemeChoice } from "./theme.js";
	import { kitText } from "../i18n/kit-text.svelte.js";

	/**
	 * System, Light and Dark as a toggle group of three, from Deploybot's console. Icons only below
	 * 1024 px, with each name in a tooltip; the names show from `lg`. Each choice is 44 x 44 px to
	 * tap below 640 px. Pass the `createTheme` object.
	 */
	let {
		theme,
		labels = {},
	}: {
		theme: Theme;
		/** The group's name and each choice's name, for another language. */
		labels?: Partial<Record<ThemeChoice | "group", string>>;
	} = $props();

	const icons: Record<ThemeChoice, Component> = { system: Monitor, light: Sun, dark: Moon };
	const names = { group: "theme", system: "theme_system", light: "theme_light", dark: "theme_dark" } as const;
	const choices: ThemeChoice[] = ["system", "light", "dark"];

	function name(key: ThemeChoice | "group"): string {
		return labels[key] ?? kitText(names[key]);
	}

	// Pressing the current choice again would empty a single toggle group: the value stays the
	// theme's, so one choice always shows pressed.
	function choose(value: string) {
		if (value === "system" || value === "light" || value === "dark") theme.set(value);
	}
</script>

<Tooltip.Provider>
	<ToggleGroup.Root
		type="single"
		bind:value={() => theme.choice, choose}
		variant="outline"
		size="sm"
		aria-label={name("group")}
		data-slot="theme-switch"
	>
		{#each choices as choice (choice)}
			{@const Icon = icons[choice]}
			<Tooltip.Root>
				<Tooltip.Trigger>
					{#snippet child({ props })}
						<ToggleGroup.Item
							{...props}
							value={choice}
							aria-label={name(choice)}
							aria-current={choice === theme.choice ? "true" : undefined}
							class="max-sm:min-h-11 max-sm:min-w-11"
						>
							<Icon class="size-4" aria-hidden="true" />
							<span class="max-lg:hidden">{name(choice)}</span>
						</ToggleGroup.Item>
					{/snippet}
				</Tooltip.Trigger>
				<!-- From lg the name shows beside the icon, so the tooltip would repeat it. -->
				<Tooltip.Content class="lg:hidden">{name(choice)}</Tooltip.Content>
			</Tooltip.Root>
		{/each}
	</ToggleGroup.Root>
</Tooltip.Provider>
