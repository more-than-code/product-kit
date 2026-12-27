type $$ComponentProps = {
    /** The parent page, such as `/docs`. */
    href: string;
    /** The parent page's name, as the header or its title says it. */
    label: string;
    /** What the line is, for a screen reader, in the page's language. */
    navLabel?: string;
};
declare const WayBack: import("svelte").Component<$$ComponentProps, {}, "">;
type WayBack = ReturnType<typeof WayBack>;
export default WayBack;
