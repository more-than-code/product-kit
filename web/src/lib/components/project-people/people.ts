import { kitText } from "../i18n/kit-text.svelte.js";

/** A project role of `server/project`. */
export type ProjectRole = "admin" | "member" | "viewer";
/** All of them, from most to least privileged. */
export const PROJECT_ROLES: readonly ProjectRole[] = ["admin", "member", "viewer"];

/** Who in the organization can open a project (`server/project`). */
export type Visibility = "private" | "org_view" | "org_work";
export const VISIBILITIES: readonly Visibility[] = ["private", "org_view", "org_work"];

/** What every list here shows about a person. */
export type Person = {
	id: string | number;
	/** Their name, or the login a product knows them by. Without one the email is the name. */
	name?: string | null;
	/** Only in an answer to somebody who may see it. What is here shows. */
	email?: string | null;
	/** The address of their picture, as `Avatar` takes it. */
	avatarUrl?: string | null;
	/** The person looking at the page. */
	you?: boolean;
};

/** One person on a project: the fields of `project.Access` beside who they are. */
export type ProjectPerson = Person & {
	/** The role that holds. */
	role: ProjectRole;
	/** Where it comes from. */
	source: "project" | "org" | "visibility" | "outside";
	/** The role they were given on this project, empty for none. */
	own?: ProjectRole | "" | null;
	/**
	 * The product's own name for a role with rules of its own, such as one "Owner" a project. It shows
	 * instead of the kit's, and the role can then neither change nor go in the panel, nor its holder leave.
	 */
	fixedRole?: string;
};

/** One member of an organization, with their role of `server/role`. */
export type OrgMember = Person & { role: "owner" | "admin" | "member" };

export function personName(person: Person): string {
	return person.name || person.email || kitText("person_unnamed");
}

export function roleText(role: ProjectRole | OrgMember["role"]): string {
	return kitText(`role_${role}`);
}
