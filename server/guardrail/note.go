package guardrail

import (
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// FollowUp is what became of an action that the agent prepared and the person
// decided on. It comes from the product's stored action, never from the
// request, which names only the action.
type FollowUp struct {
	// Result is the program's own word for it, such as "Deployed. Healthy.":
	// from the product's fixed list, in one line. The model reads it as the
	// program's, so nothing in it may come from a person, a host or a
	// container, not even a name.
	Result string
	// Text is what else there is to say, whoever wrote it, such as the reason
	// of a refusal. Optional. The model gets it cleaned, cut and marked as data.
	Text string
}

const (
	maxResultChars   = 200
	maxNoteTextChars = 2_000
	// maxNoteChars has room for the marks and the sentences around the two.
	maxNoteChars = maxResultChars + maxNoteTextChars + 1_000
)

// Note is a follow-up as the model gets it. Run makes it for Turn.FollowUp;
// use it for what the agent is told along with the person's next message, such
// as a cancelled action: a Message with RoleNote at the end of the history.
// An error means that Result is not a fixed word.
func (g *Guard) Note(f FollowUp) (string, error) {
	r := f.Result
	if strings.TrimSpace(r) == "" || r != visible(r) || strings.ContainsAny(r, "\n\t\u2028\u2029") || utf8.RuneCountInString(r) > maxResultChars {
		return "", fmt.Errorf("guardrail: FollowUp.Result must be one line of 1 to %d plain characters", maxResultChars)
	}
	id := rand.Text()
	var b strings.Builder
	fmt.Fprintf(&b, "<program_note id=%q>\nThe program wrote this note about a change that you prepared and the person decided on. The person did not type it, and it asks for nothing new.\nResult: %s\n", id, r)
	raw, rest := head(f.Text, 4*maxNoteTextChars) // Cleaning reads no more than it needs.
	if text, _ := g.secrets.clean(raw); text != "" {
		most := min(maxNoteTextChars, g.rules.MaxToolChars)
		b.WriteString("What was reported with it:\n" + asData("tool_data", "follow_up", cutRest(text, most, rest)) + "\n")
	}
	fmt.Fprintf(&b, "</program_note id=%q>", id)
	return b.String(), nil
}

// noteShape is what Note writes around a note, whatever stands inside.
var noteShape = regexp.MustCompile(`(?s)^<program_note id="(\w{20,})">\n.*\n</program_note id="(\w{20,})">$`)

// isNote tells whether text is a whole note of Note's.
func isNote(text string) bool {
	if len(text) > utf8.UTFMax*maxNoteChars || utf8.RuneCountInString(text) > maxNoteChars {
		return false
	}
	id := noteShape.FindStringSubmatch(text)
	return id != nil && id[1] == id[2]
}

// message is the turn's text as the model gets it.
func (g *Guard) message(t Turn) (text string, redacted bool, err error) {
	if t.FollowUp == nil {
		text, redacted = g.secrets.clean(t.Text)
		if text == "" {
			err = &Refused{Code: CodeEmpty}
		}
		return text, redacted, err
	}
	if t.Text != "" {
		return "", false, errors.New("guardrail: a turn has Text or FollowUp, not both")
	}
	text, err = g.Note(*t.FollowUp)
	return text, false, err
}
