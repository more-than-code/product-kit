package feedback_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/feedback"
	"github.com/more-than-code/product-kit/server/jsjson"
)

func parse(t *testing.T, s string) any {
	t.Helper()
	v, err := jsjson.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func body(changes ...any) *jsjson.Object {
	o := jsjson.NewObject("report_id", reportID, "kind", "defect", "title", " Mic stops ", "details", " It stops.\nTwice. ",
		"client", "web", "app_version", "0.4.4", "route", "/chat")
	for i := 0; i < len(changes); i += 2 {
		o.Set(changes[i].(string), changes[i+1])
	}
	return o
}

func TestReadReport(t *testing.T) {
	got, err := feedback.ReadReport(body("report_id", strings.ToUpper(reportID), "route", nil, "extra", 1.0))
	want := feedback.Report{ID: reportID, Draft: feedback.Draft{Kind: "defect", Title: "Mic stops", Details: "It stops.\nTwice."}, Client: "web", AppVersion: "0.4.4"}
	if err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	// The limits count UTF-16 units, as the browser does: an emoji is two.
	if _, err := feedback.ReadReport(body("title", strings.Repeat("😀", 60), "details", strings.Repeat("d", 4000), "route", strings.Repeat("r", 500))); err != nil {
		t.Errorf("at the limits: %v", err)
	}
	// Postgres refuses these in a text column, after the report was filed.
	odd, err := feedback.ReadReport(body("title", parse(t, `"a\u0000b\ud83d"`)))
	if err != nil || odd.Title == "" || strings.ContainsRune(odd.Title, 0) || strings.ToValidUTF8(odd.Title, "") != odd.Title {
		t.Errorf("title %q, %v", odd.Title, err)
	}

	for name, c := range map[string]struct {
		body any
		code string
	}{
		"no body":          {nil, "invalid_report_id"},
		"an array":         {[]any{"report"}, "invalid_body"},
		"id":               {body("report_id", "not-a-uuid"), "invalid_report_id"},
		"kind":             {body("kind", "praise"), "invalid_kind"},
		"title":            {body("title", "two\nlines"), "invalid_title"},
		"long title":       {body("title", strings.Repeat("😀", 60)+"x"), "invalid_title"},
		"blank title":      {body("title", "\x00 "), "invalid_title"},
		"number":           {body("title", 5.0), "invalid_title"},
		"details":          {body("details", "   "), "invalid_details"},
		"long details":     {body("details", strings.Repeat("d", 4001)), "invalid_details"},
		"client":           {body("client", "desktop"), "invalid_client"},
		"claims to be MCP": {body("client", "mcp"), "invalid_client"},
		"route":            {body("route", strings.Repeat("r", 501)), "invalid_route"},
		"version":          {body("app_version", 12.0), "invalid_app_version"},
		"long version":     {body("app_version", strings.Repeat("9", 65)), "invalid_app_version"},
		"the first of two": {body("client", "desktop", "kind", "praise"), "invalid_kind"},
	} {
		_, err := feedback.ReadReport(c.body)
		status, code, ok := feedback.Status(err)
		if status != 400 || code != c.code || !ok {
			t.Errorf("%s: %d %s, want 400 %s", name, status, code, c.code)
		}
	}
}

func TestReadDraft(t *testing.T) {
	d, err := feedback.ReadDraft(parse(t, `{"kind":"requirement","title":" Dark mode ","details":"For drills"}`))
	if want := (feedback.Draft{Kind: "requirement", Title: "Dark mode", Details: "For drills"}); err != nil || d != want {
		t.Errorf("got %+v, %v", d, err)
	}
	_, err = feedback.ReadDraft(jsjson.NewObject("kind", "defect", "title", "t", "details", strings.Repeat("d", 4001)))
	if _, code, _ := feedback.Status(err); code != "invalid_details" {
		t.Errorf("long details: %v", err)
	}
}

func TestSendChecksTheReport(t *testing.T) {
	s := newSetup(t)
	r := micReport()
	r.Title = "two\nlines"
	var invalid *feedback.Invalid
	if _, err := s.send(t, learner("7"), r); !errors.As(err, &invalid) || invalid.Code != "invalid_title" {
		t.Errorf("error %v", err)
	}
	r = micReport()
	r.Client, r.Route = feedback.ClientMCP, ""
	from := learner("7")
	from.Source = "tutored-mcp"
	if _, err := s.send(t, from, r); err != nil {
		t.Fatal(err)
	}
	if b := string(s.dd.Posts()[0].Body); !strings.Contains(b, `"surface":"mcp"`) || !strings.Contains(b, `"platform":"mcp"`) {
		t.Errorf("sent %s", b)
	}
}

func TestStatus(t *testing.T) {
	for err, want := range map[error]string{
		feedback.ErrDailyLimit:                         "429 rate_limited true",
		feedback.ErrNotFound:                           "404 report_not_found true",
		feedback.ErrClosed:                             "409 report_closed true",
		feedback.ErrFull:                               "409 report_full true",
		feedback.ErrGone:                               "410 report_gone true",
		feedback.ErrProductLimit:                       "503 reports_unavailable true",
		feedback.ErrUnavailable:                        "503 reports_unavailable true",
		fmt.Errorf("wrapped: %w", feedback.ErrNotSent): "502 report_not_sent true",
		errors.New("database"):                         "0  false",
	} {
		status, code, ok := feedback.Status(err)
		if got := fmt.Sprintf("%d %s %t", status, code, ok); got != want {
			t.Errorf("%v: %s, want %s", err, got, want)
		}
	}
}

// Tutored's own cases (ttd-backend internal/routes/reporttool_test.go).
func TestProposeTool(t *testing.T) {
	tool := feedback.ProposeTool("Draft a report.", func(p feedback.Proposal) string {
		if p.Report == nil {
			return "No card shown: " + p.Error
		}
		return "Not sent yet: " + p.Report.Title
	})
	run := func(input string) (any, string) {
		t.Helper()
		out, err := tool.Run(t.Context(), json.RawMessage(input))
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		return out, string(b)
	}
	for _, c := range []struct{ in, want, tell string }{
		{`{"kind":"defect","title":" Mic stops ","details":" It stops after one word. "}`,
			`{"report":{"kind":"defect","title":"Mic stops","details":"It stops after one word."}}`, "Not sent yet: Mic stops"},
		{`{"kind":"requirement","title":"Dark mode\r\n for drills","details":"Line one\nline two"}`,
			`{"report":{"kind":"requirement","title":"Dark mode for drills","details":"Line one\nline two"}}`, "Not sent yet: Dark mode for drills"},
		{`{"kind":"other","title":"t","details":"d"}`, `{"report":{"kind":"defect","title":"t","details":"d"}}`, "Not sent yet: t"},
		{`{"kind":"defect","title":"  ","details":"d"}`, `{"error":"missing_title"}`, "No card shown: missing_title"},
		{`{"kind":"defect","title":"t"}`, `{"error":"missing_details"}`, "No card shown: missing_details"},
		{`{"title":5,"details":"d"}`, `{"error":"missing_title"}`, "No card shown: missing_title"},
		{`[]`, `{"error":"missing_title"}`, "No card shown: missing_title"},
	} {
		out, got := run(c.in)
		if got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.in, got, c.want)
		}
		if tell := tool.ModelOutput(agent.Call{}, out); tell != c.tell {
			t.Errorf("%s: the model is told %q", c.in, tell)
		}
	}
	if _, err := tool.Run(t.Context(), json.RawMessage(`{`)); err == nil {
		t.Error("broken input passed")
	}
	if tool.Name != "propose_report" || feedback.ToolSend != "send_report" || tool.Schema["type"] != "object" ||
		!strings.HasPrefix(string(tool.SchemaJSON), `{"type":"object","properties":{"kind":`) {
		t.Errorf("tool %s %s", tool.Name, tool.SchemaJSON)
	}
}

func TestProposalIsAlwaysSendable(t *testing.T) {
	for _, text := range []string{strings.Repeat("a", 9000), strings.Repeat("a😀", 3000), strings.Repeat("ab ", 3000), strings.Repeat("a\n", 3000)} {
		p := feedback.Propose(jsjson.NewObject("title", text, "details", text))
		if p.Report == nil {
			t.Fatalf("no report: %s", p.Error)
		}
		if _, err := feedback.ReadDraft(jsjson.NewObject("kind", p.Report.Kind, "title", p.Report.Title, "details", p.Report.Details)); err != nil {
			t.Errorf("%.10q: the card's own text is refused: %v", text, err)
		}
		if n := jsjson.Len16(p.Report.Details); n < feedback.MaxDetails-2 {
			t.Errorf("%.10q: cut to %d", text, n)
		}
	}
}

func TestDraftID(t *testing.T) {
	secret := []byte("0123456789abcdef")
	d := feedback.Draft{Kind: "defect", Title: "t", Details: "d"}
	id := feedback.DraftID(secret, "7", d, now)
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-8[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) {
		t.Errorf("id %s", id)
	}
	if feedback.DraftID(secret, "7", d, now.In(time.FixedZone("NZ", 13*3600)).Add(time.Hour)) != id {
		t.Error("the same report on the same day has another id")
	}
	idea, title := d, d
	idea.Kind, title.Title = "requirement", "td"
	title.Details = ""
	for name, other := range map[string]string{
		"secret": feedback.DraftID([]byte("fedcba9876543210"), "7", d, now),
		"user":   feedback.DraftID(secret, "8", d, now),
		"kind":   feedback.DraftID(secret, "7", idea, now),
		"text":   feedback.DraftID(secret, "7", title, now),
		"day":    feedback.DraftID(secret, "7", d, now.Add(24*time.Hour)),
	} {
		if other == id {
			t.Errorf("another %s has the same id", name)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a short secret passed")
		}
	}()
	feedback.DraftID([]byte("short"), "7", d, now)
}
