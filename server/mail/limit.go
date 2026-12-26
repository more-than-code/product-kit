package mail

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/more-than-code/product-kit/server/ratelimit"
)

// ErrLimited is what a Sender from Limit answers once its kind of mail has had
// its share, wrapped with the time left. Nothing was sent.
var ErrLimited = errors.New("mail: this kind of mail reached its limit")

// Limit gives one kind of mail its own share of what the provider sends: next
// gets at most r.Limit mails in each r.Window (24 hours at most, a UTC day),
// and the rest are answered with ErrLimited. r.Kind names the kind, such as
// "alert-mails"; two kinds with a name of their own never use each other's
// share up.
//
// Package account limits its own flows (account.Limits), so do not send its
// mails through this: it would hold back a notice about a change that has
// happened. It is for the mails the product thinks of itself, such as alerts.
func Limit(next Sender, l *ratelimit.Limiter, r ratelimit.Rule) (Sender, error) {
	if next == nil || l == nil {
		return nil, errors.New("mail: a limit needs a Sender and a Limiter")
	}
	if r.Kind == "" || r.Limit <= 0 || r.Window <= 0 || r.Window > ratelimit.PruneAfter {
		return nil, errors.New("mail: a limit needs a kind, a window of at most 24 hours and a positive number")
	}
	return &limited{next, l, r}, nil
}

type limited struct {
	next Sender
	l    *ratelimit.Limiter
	r    ratelimit.Rule
}

func (s *limited) Send(ctx context.Context, m Message) error {
	if err := m.Valid(); err != nil {
		return err // before it takes a slot
	}
	ok, wait, err := s.l.Allow(ctx, s.r, "all")
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w (%s, %d; again in %s)", ErrLimited, s.r.Kind, s.r.Limit, wait.Round(time.Second))
	}
	return s.next.Send(ctx, m)
}
