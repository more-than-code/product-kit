// Package mail sends one message, such as an account's verify, reset or
// change-email link, through a mail provider. Resend is the provider today
// (NewResend); Sender is the one method a caller depends on, so another
// provider can be added without changing callers, and mailtest.Recorder
// stands in for it in tests.
//
// The product writes the mail: its words, and any translation of them, stay
// in the product. Layout puts them in one look, in the product's logo and
// colours. Nothing here logs, and no error carries the address, the
// body (which holds the link) or the key: a failed send says only the
// provider's status code.
//
// There is no retry. A second try can deliver a second link; the product
// says the send failed (package account's Later hand-off runs after the
// answer) and the person asks again.
package mail

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Message is one mail to one bare address (a@example.com, no display
// name). Text is required; HTML is optional
// and, when set, is the part most clients show.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// Sender sends one Message. A nil error means the provider accepted it.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// ErrNotConfigured is returned by NewResend when the key or the sender
// address is missing: the product refuses what needs mail before it
// calls account, instead of issuing a link nobody receives.
var ErrNotConfigured = errors.New("mail: not configured")

// ErrInvalid is returned by Send for a message that cannot go out as it
// is: no address, more than one, no subject or text, or a line break in
// the address or subject.
var ErrInvalid = errors.New("mail: invalid message")

// StatusError is a provider's refusal: its HTTP status and nothing else.
type StatusError struct {
	Status int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("mail: provider answered %d", e.Status)
}

// maxField bounds the address and the subject; bodies are bounded by the
// provider.
const maxField = 998

// Valid checks a message's shape. Send calls it; a product may call it
// earlier.
func (m Message) Valid() error {
	to := strings.TrimSpace(m.To)
	switch {
	case to == "" || len(to) > maxField,
		strings.ContainsAny(to, "\r\n,; \t<>\"()"),
		strings.Count(to, "@") != 1,
		strings.TrimSpace(m.Subject) == "" || len(m.Subject) > maxField,
		strings.ContainsAny(m.Subject, "\r\n"),
		strings.TrimSpace(m.Text) == "":
		return ErrInvalid
	}
	return nil
}
