<script lang="ts">
	import type { ComponentProps } from "svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import { GOOGLE_LOGO } from "./google-logo.js";
	import SubmitButton from "./submit-button.svelte";

	/**
	 * "Continue with Google", in the light and dark colours that Google's branding rules fix, so this file is an
	 * exception to the kit's rule on literal colours: https://developers.google.com/identity/branding-guidelines
	 */
	let props: Omit<ComponentProps<typeof SubmitButton>, "children" | "variant" | "type" | "class"> = $props();
</script>

<SubmitButton
	{...props}
	type="button"
	variant="outline"
	class="gap-2.5 border-[#747775] bg-white text-[#1F1F1F] hover:bg-[#F2F2F2] hover:text-[#1F1F1F] dark:border-[#8E918F] dark:bg-[#131314] dark:text-[#E3E3E3] dark:hover:bg-[#262627] dark:hover:text-[#E3E3E3]"
>
	<img src={GOOGLE_LOGO} alt="" width="20" height="20" class="size-5 shrink-0" />{kitText("signin_google")}
</SubmitButton>
