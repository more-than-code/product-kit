package limits

import (
	"encoding/json"
	"fmt"
)

// ToolGetLimits is the tool with which an agent reads an account's limits, the same name in every
// product. It takes nothing and answers with an Answer; it reads only.
const ToolGetLimits = "get_limits"

// ToolDescription is what every product's ToolGetLimits says first. A product adds what its own limits
// count.
const ToolDescription = "How much this person may have here and has used: limits, each with what it counts, used, max " +
	"(null when there is no limit), percent, level (fine, near from 80 percent used, or full), help (what makes room) and, " +
	"for one that starts again each day, resetsAt. server, for operators of this product only, is how full the server " +
	"itself is, in the same form. Call it before adding many of something, or when a tool answers limit_reached. When a " +
	"level is near or full, tell the person what is filling up and suggest what help says; never delete anything to make " +
	"room unless they ask."

const useSchema = `{"type":"array","items":{"type":"object","properties":{` +
	`"limit":{"type":"string"},"used":{"type":"integer"},"max":{"type":["integer","null"]},` +
	`"percent":{"type":"integer"},"level":{"type":"string","enum":["fine","near","full"]},` +
	`"what":{"type":"string"},"help":{"type":"string"},"resetsAt":{"type":"string","format":"date-time"}` +
	`},"required":["limit","used","max","percent","level","what","help"]}}`

// ToolInput is the input schema of ToolGetLimits: no arguments.
func ToolInput() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)
}

// ToolOutput is the schema of an Answer, for a product whose tools publish one.
func ToolOutput() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"limits":` + useSchema + `,"server":` + useSchema + `},"required":["limits"]}`)
}

// Answer is what ToolGetLimits answers, and what a limits page reads.
type Answer struct {
	// Limits is the Summary of the person who asks.
	Limits []Use `json:"limits"`
	// Server is Server.Summary, for the product's operators only: leave it nil for anyone else.
	Server []Use `json:"server,omitempty"`
}

// Warning is a sentence for the answer of the call that took the account's use to Near or Full, to
// stand beside its result, or "" for any other call. A Daily limit has none, and neither has a call by
// someone else than the account: it would tell them how much the account has.
func (a Added) Warning() string {
	u := a.After
	if !a.Own || u.ResetsAt != nil || u.Level == a.Before.Level {
		return ""
	}
	what := whole(u.What, a.across)
	if u.Level == Full {
		return fmt.Sprintf("this reached the limit of %s; to add more, %s", what, u.Help)
	}
	return fmt.Sprintf("%d %% of the limit of %s is used now; to make room, %s", u.Percent, what, u.Help)
}
