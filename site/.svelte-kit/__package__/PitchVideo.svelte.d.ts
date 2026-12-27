type $$ComponentProps = {
    /** The page made with `playerPage()`, such as `/video/player`. */
    player: string;
    /** The cover picture: the film's first frame, so nothing jumps when it starts. */
    cover: string;
    /** What the film is, in a few words. */
    title: string;
    /** How long it is, such as `1:00`. */
    length: string;
    /** Everything the film says, one entry per paragraph. */
    words: readonly string[];
    /** A line under the film, such as "The people and numbers are made up." */
    note?: string;
    /** The cover's size in pixels. The film fills 16:9 either way. */
    width?: number;
    height?: number;
    /** The words in the page's language. */
    labels?: Partial<Record<"watch" | "read", string>>;
};
declare const PitchVideo: import("svelte").Component<$$ComponentProps, {}, "">;
type PitchVideo = ReturnType<typeof PitchVideo>;
export default PitchVideo;
