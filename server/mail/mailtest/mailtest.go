// Package mailtest has a mail.Sender for tests that keeps what it was
// asked to send.
package mailtest

import (
	"context"
	"sync"

	"github.com/more-than-code/product-kit/server/mail"
)

// Recorder is a mail.Sender that keeps each valid message and returns Err
// (nil by default) for every send. It is safe for concurrent use, so a
// product's Later hand-off can send from another goroutine.
type Recorder struct {
	mu   sync.Mutex
	sent []mail.Message
	// Err, when set, is returned by Send and the message is not kept.
	Err error
}

var _ mail.Sender = (*Recorder)(nil)

// Send checks the message as Resend does, then keeps it.
func (r *Recorder) Send(_ context.Context, m mail.Message) error {
	if err := m.Valid(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	r.sent = append(r.sent, m)
	return nil
}

// Sent returns a copy of the messages kept so far, in order.
func (r *Recorder) Sent() []mail.Message {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]mail.Message(nil), r.sent...)
}

// Last returns the newest message kept, and false when there is none.
func (r *Recorder) Last() (mail.Message, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.sent) == 0 {
		return mail.Message{}, false
	}
	return r.sent[len(r.sent)-1], true
}
