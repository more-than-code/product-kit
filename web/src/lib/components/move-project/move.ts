import { readAnswer } from "../i18n/error-text.js";

/** The answer of `server/org`'s `Mover.Preview`. */
export type MovePreview = {
	/** People who reach the project now and will not after the move. */
	people: number;
	/** Pending invitations and share links, which the move revokes. */
	invites: number;
	/** How many of each of the product's own kinds hold the project. */
	blockers: Record<string, number>;
	/** The other organization has a project with this name. */
	name_taken: boolean;
};

/** The answer of `Mover.Move`. The warnings are the product's, in its own words. */
export type MoveResult = { warnings?: { code: string; message: string }[] | null };

export type MoveBlockers = Pick<MovePreview, "blockers" | "name_taken">;

/** What holds the project, from a `project_move_blocked` refusal; `null` for any other, and for one that names nothing. */
export function moveBlockers(error: unknown): MoveBlockers | null {
	if (readAnswer(error).code !== "project_move_blocked") return null;
	const answer = error as Partial<MoveBlockers> & { payload?: Partial<MoveBlockers> | null };
	const from = answer.payload ?? answer;
	const held = { blockers: from.blockers ?? {}, name_taken: from.name_taken === true };
	return held.name_taken || Object.values(held.blockers).some((count) => count > 0) ? held : null;
}
