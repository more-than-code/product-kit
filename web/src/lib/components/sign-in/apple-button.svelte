<script lang="ts">
	import type { ComponentProps } from "svelte";
	import { kitText } from "../i18n/kit-text.svelte.js";
	import type { AppleLogo } from "./providers.js";
	import SubmitButton from "./submit-button.svelte";

	/**
	 * "Continue with Apple", by Apple's rules for a button of one's own, so this file is an exception to the kit's rule
	 * on literal colours: black on a light page and white on a dark one, the logo file as tall as the button and
	 * uncut, the title 43% of that height (https://developer.apple.com/design/human-interface-guidelines/sign-in-with-apple).
	 */
	let { logo, ...props }: { logo: AppleLogo } & Omit<ComponentProps<typeof SubmitButton>, "children" | "variant" | "type" | "class"> = $props();
</script>

<SubmitButton
	{...props}
	type="button"
	variant="outline"
	class="h-10 gap-0 border-0 bg-black py-0 text-[17px] text-white hover:bg-black/85 hover:text-white max-sm:h-11 max-sm:text-[19px] dark:bg-white dark:text-black dark:hover:bg-white/85 dark:hover:text-black"
>
	<img src={logo.white} alt="" class="h-10 w-auto shrink-0 max-sm:h-11 dark:hidden" /><img src={logo.black} alt="" class="hidden h-10 w-auto shrink-0 max-sm:h-11 dark:block" />{kitText("signin_apple")}
</SubmitButton>
