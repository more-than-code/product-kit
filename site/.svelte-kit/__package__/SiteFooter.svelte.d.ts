import type { Snippet } from "svelte";
import type { SisterProduct, SiteLink } from "./types.js";
type $$ComponentProps = {
    /** The Docs page; null when there is none. */
    docs?: string | null;
    /** The guide for AI agents; null when there is none. */
    llms?: string | null;
    privacy?: string | null;
    terms?: string | null;
    /** This site's own public repository; leave it out when the repository is private. */
    source?: string | null;
    /** The product's contact address. */
    email: string;
    /** Links only this site has, after Docs. */
    extra?: readonly SiteLink[];
    /** The sister products, under the links. None by default. */
    family?: readonly SisterProduct[];
    /** The day the published content last changed, as `siteUpdated()` gives it: YYYY-MM-DD. */
    updated: string;
    /** How the date is written, such as `zh-CN`. */
    locale?: string;
    /** The words in the page's language. */
    labels?: Partial<Record<"site" | "docs" | "llms" | "privacy" | "terms" | "source" | "updated" | "family", string>>;
    /** A line only this site has, such as a licence, under the links. */
    children?: Snippet;
};
declare const SiteFooter: import("svelte").Component<$$ComponentProps, {}, "">;
type SiteFooter = ReturnType<typeof SiteFooter>;
export default SiteFooter;
