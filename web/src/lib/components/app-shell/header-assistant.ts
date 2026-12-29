import type { Component } from "svelte";

/** The header's way to the product's assistant. */
export type HeaderAssistant = {
	/** Its spoken name and tooltip, also the title of its panel: "Assistant". */
	label: string;
	/** A line icon in the text's colour, such as a variant of the product's logo. The header sets its size. */
	icon: Component;
	/** The assistant's panel is open. */
	open: boolean;
	/** Opens the panel, or closes it. */
	onclick: () => void;
};
