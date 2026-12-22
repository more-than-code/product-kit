<script lang="ts">
	import { Toaster as Sonner, type ToasterProps as SonnerProps } from "svelte-sonner";
	import Loader2Icon from '@lucide/svelte/icons/loader-2';
	import CircleCheckIcon from '@lucide/svelte/icons/circle-check';
	import OctagonXIcon from '@lucide/svelte/icons/octagon-x';
	import InfoIcon from '@lucide/svelte/icons/info';
	import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';
	import { kitText } from "../i18n/kit-text.svelte.js";

	let { ...restProps }: SonnerProps = $props();

	// No mode-watcher: follow the `dark` class on <html>, which each product's theme
	// switch keeps current. A `theme` prop, passed through restProps, overrides it.
	const toasterTheme = (root: HTMLElement | null): "light" | "dark" =>
		root?.classList.contains("dark") ? "dark" : "light";

	let theme = $state(toasterTheme(typeof document === "undefined" ? null : document.documentElement));

	$effect(() => {
		const root = document.documentElement;
		const sync = () => (theme = toasterTheme(root));
		sync();
		const observer = new MutationObserver(sync);
		observer.observe(root, { attributes: true, attributeFilter: ["class"] });
		return () => observer.disconnect();
	});
</script>

<Sonner
	{theme}
	containerAriaLabel={kitText("notifications")}
	closeButtonAriaLabel={kitText("toast_close")}
	class="toaster group"
	style="--normal-bg: var(--color-popover); --normal-text: var(--color-popover-foreground); --normal-border: var(--color-border);"
	toastOptions={{
		classes: {
			toast: "cn-toast",
		},
	}}
	{...restProps}
>
	{#snippet loadingIcon()}
		<Loader2Icon class="size-4 animate-spin" />
	{/snippet}
	{#snippet successIcon()}
		<CircleCheckIcon class="size-4" />
	{/snippet}
	{#snippet errorIcon()}
		<OctagonXIcon class="size-4" />
	{/snippet}
	{#snippet infoIcon()}
		<InfoIcon class="size-4" />
	{/snippet}
	{#snippet warningIcon()}
		<TriangleAlertIcon class="size-4" />
	{/snippet}
</Sonner>
