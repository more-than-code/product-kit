import type { SiteIdentity } from "./types.js";
type $$ComponentProps = {
    /** What every page shares: keep it once, beside the site's other addresses. */
    site: SiteIdentity;
    title: string;
    description: string;
    /** The page's path, such as `/docs`; the home page is `/`. */
    path: string;
    /** The same page in each language, this one included. Leave out when there is only one. */
    alternates?: readonly {
        lang: string;
        path: string;
    }[];
};
declare const SiteHead: import("svelte").Component<$$ComponentProps, {}, "">;
type SiteHead = ReturnType<typeof SiteHead>;
export default SiteHead;
