<script lang="ts" module>
	import type { VersionItem } from "../lib/components/version-history/index.js";
	export type Saved = VersionItem & { approved?: boolean };
</script>

<script lang="ts">
	import type { ComponentProps } from "svelte";
	import { VersionList } from "../lib/components/version-history/index.js";

	let props: Omit<ComponentProps<typeof VersionList<Saved>>, "badges"> = $props();
</script>

<VersionList {...props}>
	{#snippet badges(version)}{#if version.approved}<b>Approved</b>{/if}{/snippet}
</VersionList>
