package approval

// The names every product gives assistants for a change that waits (Joe, 2026-12-22). A product uses
// these constants, never its own strings.
const (
	CodeApprovalRequired = "approval_required" // the error code of a held write
	ToolGetChange        = "get_change"        // the tool that reads a change's outcome
)
