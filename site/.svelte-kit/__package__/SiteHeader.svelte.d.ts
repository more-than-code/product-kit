import type { Snippet } from "svelte";
import type { SiteLanguage, SiteLink } from "./types.js";
type $$ComponentProps = {
    /** The product's name: what a screen reader calls the brand link. */
    name: string;
    /** The brand's picture, at most 32 px high, with an empty `alt`. */
    logo: Snippet;
    /** The name written beside the picture. Leave it out when the picture holds the name. */
    text?: string;
    /** Written instead of `text` below 360 px. */
    shortText?: string;
    /** The home page in the page's language. */
    home?: string;
    /** The page links, most important first. */
    links: readonly SiteLink[];
    /** The product's public repository, and what a screen reader calls it, such as "Example on GitHub". */
    github?: SiteLink;
    /** Leave it out while the product takes no sign-ins. */
    signIn?: {
        href: string;
        label?: string;
    };
    /** Every language of the site, this page's included. */
    languages?: readonly SiteLanguage[];
    /** The `id` of the page's language. */
    language?: string;
    /** Called with the chosen `id`, for a site that switches language in the browser (languages without `href`). */
    onlanguage?: (id: string) => void;
    /** The words in the page's language. */
    labels?: Partial<Record<"main" | "menu" | "language", string>>;
};
declare const SiteHeader: import("svelte").Component<$$ComponentProps, {}, "">;
type SiteHeader = ReturnType<typeof SiteHeader>;
export default SiteHeader;
