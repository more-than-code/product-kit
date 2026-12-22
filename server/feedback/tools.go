package feedback

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/jsjson"
)

const draftSchema = `{"type":"object","properties":{` +
	`"kind":{"type":"string","enum":["defect","requirement"],"description":"defect: something in the app does not work as it should. requirement: an idea or a request for something new."},` +
	`"title":{"type":"string","description":"One line, at most 120 characters, naming the problem or idea."},` +
	`"details":{"type":"string","description":"At most 4000 characters: what the person did, what happened and what they expected (for an idea: what they want and why), with the device or screen if they said."}` +
	`},"required":["kind","title","details"],"additionalProperties":false}`

// DraftSchema is the input schema of both ToolPropose and ToolSend.
func DraftSchema() json.RawMessage { return json.RawMessage(draftSchema) }

// Proposal is ToolPropose's output, what the card is drawn from: {"report": {kind, title,
// details}}, or {"error": code} when the model left out the title or the details.
type Proposal struct {
	Report *Draft `json:"report,omitempty"`
	Error  string `json:"error,omitempty"`
}

var lineBreaks = regexp.MustCompile(`\s*[\r\n]+\s*`)

// Propose cuts the model's draft to what ReadReport takes: the kind is a defect unless it says
// requirement, the title goes on one line, both texts are trimmed and cut to their limits.
func Propose(args any) Proposal {
	o, ok := args.(*jsjson.Object)
	if !ok {
		o = jsjson.NewObject()
	}
	text := func(key string) string {
		s, _ := o.Value(key).(string)
		return clean(s)
	}
	d := Draft{
		Kind:    KindDefect,
		Title:   cut(lineBreaks.ReplaceAllString(text("title"), " "), MaxTitle),
		Details: cut(text("details"), MaxDetails),
	}
	if o.Value("kind") == KindRequirement {
		d.Kind = KindRequirement
	}
	switch {
	case d.Title == "":
		return Proposal{Error: CodeMissingTitle}
	case d.Details == "":
		return Proposal{Error: CodeMissingDetails}
	}
	return Proposal{Report: &d}
}

// cut keeps at most n UTF-16 units of s, never half a character, and trims what is left.
func cut(s string, n int) string {
	units := 0
	for i, r := range s {
		units++
		if r > 0xFFFF {
			units++
		}
		if units > n {
			return jsjson.Trim(s[:i])
		}
	}
	return s
}

// ProposeTool is ToolPropose for the in-app chat. It sends nothing: the app shows the Proposal as
// an editable card, and the person's Send calls the product's route. The product writes the
// description, and tell, the text the model gets for a proposal. tell must say that nothing is
// sent yet, or the model may say it was.
func ProposeTool(description string, tell func(Proposal) string) agent.Tool {
	var schema map[string]any
	if err := json.Unmarshal([]byte(draftSchema), &schema); err != nil {
		panic("feedback: draft schema: " + err.Error())
	}
	return agent.Tool{
		Name: ToolPropose, Description: description, Schema: schema, SchemaJSON: DraftSchema(),
		Run: func(_ context.Context, input json.RawMessage) (any, error) {
			args, err := jsjson.Parse(input)
			if err != nil {
				return nil, &Invalid{CodeInvalidBody}
			}
			return Propose(args), nil
		},
		ModelOutput: func(_ agent.Call, output any) string {
			p, _ := output.(Proposal)
			return tell(p)
		},
	}
}

// DraftID is the report id for a draft that has no card, which is what ToolSend gets: the same
// text from the same user on the same UTC day is the same report, so an assistant's retry files
// nothing new. secret is any server secret of the product, at least 16 bytes. It keeps Defect
// Drainer, which knows the text, from working out the user id behind Key by trying them all.
func DraftID(secret []byte, userID string, d Draft, now time.Time) string {
	if len(secret) < 16 {
		panic("feedback: DraftID needs a secret of at least 16 bytes")
	}
	// A JSON array keeps the parts apart whatever they contain.
	msg := jsjson.MustMarshal([]any{"feedback.DraftID", userID, now.UTC().Format(time.DateOnly), d.Kind, d.Title, d.Details})
	mac := hmac.New(sha256.New, secret)
	mac.Write(msg)
	b := mac.Sum(nil)[:16]
	b[6] = b[6]&0x0f | 0x80 // version 8: made by the application's own rule
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
