// Package role names the organization roles every product uses (owner,
// admin, member) and ranks them. Which role may do what stays in each
// product, and so do product-only roles such as "project" (an org reached
// only through a project), which rank as no org role. The roles on one
// project are server/project's.
package role

// The organization roles, from most to least privileged.
const (
	Owner  = "owner"
	Admin  = "admin"
	Member = "member"
)

// Rank orders the organization roles: Owner 3, Admin 2, Member 1, and 0 for
// anything else, including "" (not a member).
func Rank(role string) int {
	switch role {
	case Owner:
		return 3
	case Admin:
		return 2
	case Member:
		return 1
	}
	return 0
}

// AtLeast reports whether role is an organization role at least as
// privileged as min. It is false when either is not an organization role, so
// an unknown min never lets anyone through.
func AtLeast(role, min string) bool {
	r, m := Rank(role), Rank(min)
	return r > 0 && m > 0 && r >= m
}

// Valid reports whether role is one of the organization roles.
func Valid(role string) bool { return Rank(role) > 0 }
