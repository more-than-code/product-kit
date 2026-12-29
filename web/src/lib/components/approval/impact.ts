/**
 * How serious a decision is. `low`: only records change, and it can be undone. `medium`: it gives
 * someone power or lets them see something, or changes what runs. `high`: it stops, replaces or
 * deletes something, or cannot be undone.
 */
export type ApprovalSeverity = "low" | "medium" | "high";

/**
 * What a decision can touch, in the one order every page shows. The kit owns the list, so an icon
 * means the same in every product; a product's strip shows the ones its approvals can touch.
 */
export const APPROVAL_TOUCHES = ["access", "host_files", "programs", "secrets", "data", "sharing", "skills", "rules"] as const;

export type ApprovalTouch = (typeof APPROVAL_TOUCHES)[number];

/**
 * What the person sees at a glance. The product works it out from the stored request with a fixed
 * table of its own; whoever asked, such as an agent, never sets it.
 */
export type ApprovalImpact = {
	severity: ApprovalSeverity;
	/** What kind of decision it is, after the level's word: "Permission", "Database restore". */
	kind?: string;
	/** Why it has this level, in one line: "Gives a project power on a machine". */
	reason: string;
	/**
	 * Every touch of the product's strip, the same ones on all its pages: `true` is lit, `false` is
	 * struck out.
	 */
	touches: Partial<Record<ApprovalTouch, boolean>>;
};

/** The level to draw: one this release does not know is `high`, never something milder. */
export const shownSeverity = (severity: ApprovalSeverity): ApprovalSeverity =>
	severity === "low" || severity === "medium" ? severity : "high";

/** The strip in its fixed order. Only an explicit `false` strikes a touch out. */
export const shownTouches = (touches: ApprovalImpact["touches"]): { touch: ApprovalTouch; touched: boolean }[] =>
	APPROVAL_TOUCHES.filter((touch) => Object.hasOwn(touches, touch)).map((touch) => ({ touch, touched: touches[touch] !== false }));

/** The product's own colour tokens, as `Badge` and `Notice` use them; the parts mix them from `currentColor`. */
export const SEVERITY_TONE: Record<ApprovalSeverity, string> = {
	low: "text-success",
	medium: "text-warning",
	high: "text-destructive",
};

/** The tone moved towards the text colour, so a word or an icon in it reads on the tint. */
export const TONE_TEXT = "text-[color:color-mix(in_oklab,currentColor,var(--foreground)_30%)]";

/**
 * A box in the tone. The tint is a light, vivid version of the token, at the same strength on every
 * product's card: a plain share of a dark amber turns grey on a blue one.
 */
export const TONE_BOX = "border-current/60 bg-[color:oklch(from_currentColor_0.8_min(0.18,calc(c*1.5))_h_/_0.2)]";
