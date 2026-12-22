package feedback

import (
	"regexp"
	"strings"

	"github.com/more-than-code/product-kit/server/jsjson"
)

// Kinds of report, in Defect Drainer's words.
const (
	KindDefect      = "defect"      // something does not work as it should
	KindRequirement = "requirement" // an idea; it waits for direction in Defect Drainer
)

// Clients a report comes from. ReadReport takes the first three, which an app's own card sends;
// ClientMCP is for a report a connected AI app sends with ToolSend.
const (
	ClientWeb     = "web"
	ClientIOS     = "ios"
	ClientAndroid = "android"
	ClientMCP     = "mcp"
)

// Limits of a report's fields, in UTF-16 units (what a browser counts).
const (
	MaxTitle      = 120
	MaxDetails    = 4000
	MaxRoute      = 500
	MaxAppVersion = 64
)

// Draft is what the person wrote: the fields of the card and of ToolSend.
type Draft struct {
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Details string `json:"details"`
}

// Report is one report to send.
type Report struct {
	// ID is a UUID made once per report (once per card, or DraftID). Sending the same one again
	// files nothing new.
	ID string
	Draft
	Client     string
	Route      string // the page the person was on; may be empty
	AppVersion string // may be empty
	// MatchID is a Match's ID when the person chose "Me too": the report then joins that item, or is
	// filed as a new one when the match no longer holds. Without a FollowUpStore it is ignored, and the
	// report is filed as a new one. It is not in the Row.
	MatchID string
}

// Invalid is a refused field. Its text is the error code and never the value.
type Invalid struct{ Code string }

func (e *Invalid) Error() string { return "feedback: " + e.Code }

var (
	uuid    = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	matchID = regexp.MustCompile(`^[!-~]{1,200}$`)
)

type field struct {
	key, code string
	value     *string
	optional  bool // may be absent or null
	ok        func(string) bool
}

func (d *Draft) fields() []field {
	return []field{
		{"kind", CodeInvalidKind, &d.Kind, false, func(s string) bool { return s == KindDefect || s == KindRequirement }},
		{"title", CodeInvalidTitle, &d.Title, false, func(s string) bool {
			return s != "" && jsjson.Len16(s) <= MaxTitle && !strings.ContainsAny(s, "\r\n")
		}},
		{"details", CodeInvalidDetails, &d.Details, false, func(s string) bool { return s != "" && jsjson.Len16(s) <= MaxDetails }},
	}
}

func (r *Report) fields() []field {
	// The order decides which code a body with several bad fields answers.
	list := []field{{"report_id", CodeInvalidReportID, &r.ID, false, func(s string) bool { return uuid.MatchString(strings.ToLower(s)) }}}
	list = append(list, r.Draft.fields()...)
	return append(list,
		field{"client", CodeInvalidClient, &r.Client, false, func(s string) bool {
			return s == ClientWeb || s == ClientIOS || s == ClientAndroid || s == ClientMCP
		}},
		field{"route", CodeInvalidRoute, &r.Route, true, func(s string) bool { return jsjson.Len16(s) <= MaxRoute }},
		field{"app_version", CodeInvalidAppVersion, &r.AppVersion, true, func(s string) bool { return jsjson.Len16(s) <= MaxAppVersion }},
		field{"match_id", CodeInvalidMatchID, &r.MatchID, true, func(s string) bool { return s == "" || matchID.MatchString(s) }},
	)
}

// ReadReport reads a report route's JSON body {report_id, kind, title, details, client, route?,
// app_version?, match_id?}, as jsjson.Parse or jsjson.ParseBody returned it; nil (no body) reads as {}. Text
// is trimmed. The error is an *Invalid.
func ReadReport(body any) (Report, error) {
	var r Report
	if err := read(body, r.fields()); err != nil {
		return Report{}, err
	}
	if r.Client == ClientMCP { // only the product's own MCP server says that
		return Report{}, &Invalid{CodeInvalidClient}
	}
	r.ID = strings.ToLower(r.ID)
	return r, nil
}

// ReadDraft reads ToolSend's arguments {kind, title, details} with the same rules as ReadReport.
// Unlike Propose it refuses text over a limit, so that the assistant shortens it itself.
func ReadDraft(args any) (Draft, error) {
	var d Draft
	if err := read(args, d.fields()); err != nil {
		return Draft{}, err
	}
	return d, nil
}

func read(v any, fields []field) error {
	if v == nil {
		v = jsjson.NewObject()
	}
	o, ok := v.(*jsjson.Object)
	if !ok {
		return &Invalid{CodeInvalidBody}
	}
	for _, f := range fields {
		raw := o.Value(f.key)
		s, isString := raw.(string)
		if !isString && (raw != nil || !f.optional) {
			return &Invalid{f.code}
		}
		*f.value = s
		if err := f.check(); err != nil {
			return err
		}
	}
	return nil
}

func (f field) check() error {
	*f.value = clean(*f.value)
	if !f.ok(*f.value) {
		return &Invalid{f.code}
	}
	return nil
}

// checked is r with the rules applied again, for a Report the product built itself.
func (r Report) checked() (Report, error) {
	for _, f := range r.fields() {
		if err := f.check(); err != nil {
			return Report{}, err
		}
	}
	r.ID = strings.ToLower(r.ID)
	return r, nil
}

// clean trims s as JavaScript does and drops what a Postgres text column refuses (NUL, and half
// of a surrogate pair), so that a report is never filed and then impossible to store.
func clean(s string) string {
	return jsjson.Trim(strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", ""))
}
