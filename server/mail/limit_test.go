package mail_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/mail"
	"github.com/more-than-code/product-kit/server/mail/mailtest"
	"github.com/more-than-code/product-kit/server/ratelimit"
)

func TestLimit(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	l, err := ratelimit.New(ratelimit.NewMemStore(0), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	inbox := &mailtest.Recorder{}
	limit := func(kind string) mail.Sender {
		s, err := mail.Limit(inbox, l, ratelimit.Rule{Kind: kind, Window: 24 * time.Hour, Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	alerts, digests := limit("alert-mails"), limit("digest-mails")
	good := mail.Message{To: "ada@example.com", Subject: "Hello", Text: "Hi"}

	// A message that cannot go out takes no slot.
	if err := alerts.Send(t.Context(), mail.Message{To: "ada@example.com"}); !errors.Is(err, mail.ErrInvalid) {
		t.Fatal(err)
	}
	for range 2 {
		if err := alerts.Send(t.Context(), good); err != nil {
			t.Fatal(err)
		}
	}
	if err := alerts.Send(t.Context(), good); !errors.Is(err, mail.ErrLimited) || len(inbox.Sent()) != 2 {
		t.Fatalf("the third: %v, %d sent", err, len(inbox.Sent()))
	}
	if err := digests.Send(t.Context(), good); err != nil {
		t.Errorf("one kind used another's share up: %v", err)
	}
	now = now.Add(15 * time.Hour)
	if err := alerts.Send(t.Context(), good); err != nil {
		t.Errorf("the next day: %v", err)
	}

	for name, r := range map[string]ratelimit.Rule{
		"no kind": {Window: time.Hour, Limit: 1}, "no limit": {Kind: "a", Window: time.Hour},
		"no window": {Kind: "a", Limit: 1}, "two days": {Kind: "a", Window: 48 * time.Hour, Limit: 1},
	} {
		if _, err := mail.Limit(inbox, l, r); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := mail.Limit(nil, l, ratelimit.Rule{Kind: "a", Window: time.Hour, Limit: 1}); err == nil {
		t.Error("no sender: no error")
	}
	if _, err := mail.Limit(inbox, nil, ratelimit.Rule{Kind: "a", Window: time.Hour, Limit: 1}); err == nil {
		t.Error("no limiter: no error")
	}
}

// brokenStore cannot count.
type brokenStore struct{ ratelimit.Store }

func (brokenStore) Take(context.Context, string, time.Time, int) (bool, error) {
	return false, errors.New("down")
}
func (brokenStore) Prune(context.Context, time.Time) error { return nil }

func TestLimitThatCannotCountSendsNothing(t *testing.T) {
	l, _ := ratelimit.New(brokenStore{}, nil)
	inbox := &mailtest.Recorder{}
	s, _ := mail.Limit(inbox, l, ratelimit.Rule{Kind: "a", Window: time.Hour, Limit: 1})
	err := s.Send(t.Context(), mail.Message{To: "ada@example.com", Subject: "Hello", Text: "Hi"})
	if err == nil || errors.Is(err, mail.ErrLimited) || len(inbox.Sent()) != 0 {
		t.Errorf("Send = %v, %d sent", err, len(inbox.Sent()))
	}
}
