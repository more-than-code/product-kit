package feedback

// The tool names every product uses for reporting. They are only named here, so a rename is one
// change; a product uses the constants, never its own strings.
const (
	ToolPropose = "propose_report" // the in-app chat's tool: shows an editable card, sends nothing
	ToolSend    = "send_report"    // the MCP server's tool: files the report
)

// The error codes of a report route and of ToolSend. Status maps an error to its code.
const (
	CodeInvalidBody       = "invalid_body"
	CodeInvalidReportID   = "invalid_report_id"
	CodeInvalidKind       = "invalid_kind"
	CodeInvalidTitle      = "invalid_title"
	CodeInvalidDetails    = "invalid_details"
	CodeInvalidClient     = "invalid_client"
	CodeInvalidRoute      = "invalid_route"
	CodeInvalidAppVersion = "invalid_app_version"
	CodeInvalidPictures   = "invalid_pictures" // too many, too large, or not a PNG, JPEG or WebP
	CodeInvalidMatchID    = "invalid_match_id"
	CodeRateLimited       = "rate_limited"
	CodeNotSent           = "report_not_sent"
	CodeUnavailable       = "reports_unavailable"
)

// The further codes of the routes that add to a report or delete it.
const (
	CodeInvalidAdditionID = "invalid_addition_id"
	CodeInvalidNote       = "invalid_note" // too long, or empty with no picture
	CodeReportNotFound    = "report_not_found"
	CodeReportClosed      = "report_closed"
	CodeReportFull        = "report_full"
	CodeReportGone        = "report_gone"
)

// What a Proposal's Error says is missing from the model's draft.
const (
	CodeMissingTitle   = "missing_title"
	CodeMissingDetails = "missing_details"
)
