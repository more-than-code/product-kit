<script lang="ts">
	import { NativeSelect } from "../lib/components/native-select/index.js";
	import { SettingsGroup, SettingsRow } from "../lib/components/settings/index.js";
	import { Switch } from "../lib/components/switch/index.js";

	let { onlink, error }: { onlink?: (e: MouseEvent) => void; error?: string } = $props();
	let voice = $state(false);
</script>

<SettingsGroup title="Account" kind="account" description="Signed in" id="account">
	<SettingsRow title="Ana" description="ana@example.test" data-testid="info">
		{#snippet leading()}<i data-avatar></i>{/snippet}
	</SettingsRow>
	<SettingsRow title="Signed-in devices" description="3 devices" href="/settings/devices" onclick={onlink} data-testid="link">
		{#snippet trailing()}<b data-dot></b>{/snippet}
	</SettingsRow>
</SettingsGroup>
<SettingsGroup title="Learning" kind="product">
	<SettingsRow title="Voice" description="Read replies aloud" {error}>
		{#snippet control(props)}<Switch {...props} bind:checked={voice} />{/snippet}
	</SettingsRow>
	<SettingsRow title="Language">
		{#snippet control(props)}<NativeSelect {...props}><option>English</option></NativeSelect>{/snippet}
	</SettingsRow>
</SettingsGroup>
