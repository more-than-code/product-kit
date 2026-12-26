package limits_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/limits"
	"github.com/more-than-code/product-kit/server/limits/limitstest"
	"github.com/more-than-code/product-kit/server/mail"
	"github.com/more-than-code/product-kit/server/mail/mailtest"
)

type mailing struct {
	*limits.Mailer
	t     *testing.T
	inbox *mailtest.Recorder
	clock *clock
	seen  int
}

func mailer(t *testing.T) *mailing {
	t.Helper()
	m := &mailing{t: t, inbox: &mailtest.Recorder{}, clock: &clock{now}}
	var err error
	m.Mailer, err = limits.NewMailer(limits.MailerConfig{Store: &limitstest.MemMails{}, Sender: m.inbox, Product: "Acme",
		Link: "https://app.example.com/limits", ServerLink: "https://app.example.com/operator", Now: m.clock.now})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func at(percent int64) limits.Use {
	most := int64(100)
	return limits.Use{Limit: "projects", Used: percent, Max: &most, Percent: percent, Level: limits.LevelOf(percent, most), What: "projects", Help: "delete one first"}
}

func daily(percent int64) limits.Use {
	u := at(percent)
	reset := now.Add(time.Hour)
	u.ResetsAt = &reset
	return u
}

// step is a look at one use, some time after the last. want is part of the one mail's subject, or "".
type step struct {
	after time.Duration
	use   limits.Use
	want  string
}

func (m *mailing) run(look func(context.Context, limits.Use) error, steps []step) {
	m.t.Helper()
	for i, s := range steps {
		m.clock.at = m.clock.at.Add(s.after)
		if err := look(m.t.Context(), s.use); err != nil {
			m.t.Fatalf("step %d: %v", i, err)
		}
		sent := m.inbox.Sent()
		fresh := sent[m.seen:]
		m.seen = len(sent)
		if s.want == "" && len(fresh) != 0 || s.want != "" && (len(fresh) != 1 || !strings.Contains(fresh[0].Subject, s.want)) {
			m.t.Errorf("step %d, at %d %%: mails %+v, want %q", i, s.use.Percent, fresh, s.want)
		}
	}
}

const minute, week = time.Minute, 7 * 24 * time.Hour

func (m *mailing) account(ctx context.Context, u limits.Use) error {
	return m.Account(ctx, "ann", "ann@example.com", []limits.Use{u})
}

func (m *mailing) server(ctx context.Context, u limits.Use) error {
	return m.Server(ctx, "ops@example.com", []limits.Use{u})
}

func TestAccountMails(t *testing.T) {
	for name, steps := range map[string][]step{
		"once at each step": {{0, at(79), ""}, {minute, at(80), "nearly"}, {minute, at(90), ""}, {week, at(99), ""}, {minute, at(100), "is used up"}, {week, at(100), ""}},
		"straight to full":  {{0, at(10), ""}, {minute, at(100), "is used up"}, {minute, at(90), ""}, {minute, at(100), ""}},
		"armed again under 75": {{0, at(80), "nearly"}, {48 * time.Hour, at(76), ""}, {minute, at(80), ""}, {minute, at(75), ""}, {minute, at(81), ""},
			{minute, at(74), ""}, {minute, at(80), "nearly"}},
		// The last of a small limit, deleted and made again.
		"not twice a day": {{0, at(100), "is used up"}, {minute, at(0), ""}, {minute, at(100), ""}, {24 * time.Hour, at(0), ""}, {minute, at(100), "is used up"}},
		// Filled again within the day: late, not lost.
		"a day later":         {{0, at(100), "is used up"}, {time.Hour, at(10), ""}, {8 * time.Hour, at(100), ""}, {15*time.Hour - minute, at(100), ""}, {minute, at(100), "is used up"}, {week, at(100), ""}},
		"near, a day later":   {{0, at(80), "nearly"}, {time.Hour, at(10), ""}, {time.Hour, at(80), ""}, {22 * time.Hour, at(80), "nearly"}, {48 * time.Hour, at(80), ""}},
		"full is not delayed": {{0, at(80), "nearly"}, {time.Hour, at(10), ""}, {time.Hour, at(100), "is used up"}},
		"never daily":         {{0, daily(80), ""}, {minute, daily(100), ""}},
	} {
		t.Run(name, func(t *testing.T) { m := mailer(t); m.run(m.account, steps) })
	}
}

func TestServerMails(t *testing.T) {
	for name, steps := range map[string][]step{
		"reminds after 7 days": {{0, at(80), "nearly full"}, {week - time.Second, at(85), ""}, {time.Second, at(85), "nearly full"}, {minute, at(100), "is full"},
			{week, at(90), "nearly full"}, {minute, at(100), ""}, {week, at(100), "is full"}},
		"a daily one when full, once a day": {{0, daily(80), ""}, {minute, daily(100), "is full"}, {5 * time.Hour, daily(100), ""}, {time.Hour, daily(100), "is full"}},
	} {
		t.Run(name, func(t *testing.T) { m := mailer(t); m.run(m.server, steps) })
	}
}

// A mail that does not go out is tried again after an hour, not at once and not never.
func TestMailRetry(t *testing.T) {
	m := mailer(t)
	for name, look := range map[string]func(limits.Use) error{
		"account": func(u limits.Use) error { return m.account(t.Context(), u) },
		"server":  func(limits.Use) error { return m.server(t.Context(), daily(100)) },
	} {
		before := len(m.inbox.Sent())
		m.inbox.Err = &mail.StatusError{Status: 500}
		var status *mail.StatusError
		if err := look(at(80)); !errors.As(err, &status) {
			t.Errorf("%s: %v, want the provider's refusal", name, err)
		}
		m.inbox.Err = nil
		m.clock.at = m.clock.at.Add(time.Hour - time.Second)
		if err := look(at(80)); err != nil || len(m.inbox.Sent()) != before {
			t.Errorf("%s: before the hour is over: %v, %d mails", name, err, len(m.inbox.Sent())-before)
		}
		m.clock.at = m.clock.at.Add(time.Second)
		if err := look(at(80)); err != nil || len(m.inbox.Sent()) != before+1 {
			t.Errorf("%s: after an hour: %v, %d mails", name, err, len(m.inbox.Sent())-before)
		}
	}
}

// together holds each reader until all have read, so that all of them find the same record.
type together struct {
	limitstest.MemMails
	readers sync.WaitGroup
}

func (s *together) Mailed(ctx context.Context, account string) (map[string]limits.Mailed, error) {
	all, err := s.MemMails.Mailed(ctx, account)
	s.readers.Done()
	s.readers.Wait()
	return all, err
}

func TestOneMailFromSeveralAtOnce(t *testing.T) {
	const instances = 8
	store, inbox := &together{}, &mailtest.Recorder{}
	store.readers.Add(instances)
	m, err := limits.NewMailer(limits.MailerConfig{Store: store, Sender: inbox, Product: "Acme", Link: "https://app.example.com/limits"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range instances {
		wg.Go(func() {
			if err := m.Account(t.Context(), "ann", "ann@example.com", []limits.Use{at(100)}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := len(inbox.Sent()); n != 1 {
		t.Errorf("%d mails, want 1", n)
	}
}

// failing refuses the record of one sent mail.
type failing struct {
	limitstest.MemMails
	code string
}

var errStore = errors.New("connection lost")

func (s *failing) Swap(ctx context.Context, account, code string, old, new limits.Mailed) (bool, error) {
	if code == s.code && new.Sent {
		return false, errStore
	}
	return s.MemMails.Swap(ctx, account, code, old, new)
}

// Only the limit whose record failed is mailed about again.
func TestOneRecordFails(t *testing.T) {
	store, inbox, c := &failing{code: "projects"}, &mailtest.Recorder{}, &clock{now}
	m, err := limits.NewMailer(limits.MailerConfig{Store: store, Sender: inbox, Product: "Acme", Link: "https://app.example.com/limits", Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	tokens := at(100)
	tokens.Limit, tokens.What = "tokens", "live tokens"
	uses := []limits.Use{at(100), tokens}
	if err := m.Account(t.Context(), "ann", "ann@example.com", uses); !errors.Is(err, errStore) {
		t.Errorf("%v, want the store's error", err)
	}
	store.code = ""
	c.at = c.at.Add(time.Hour)
	if err := m.Account(t.Context(), "ann", "ann@example.com", uses); err != nil {
		t.Fatal(err)
	}
	if got, _ := inbox.Last(); len(inbox.Sent()) != 2 || strings.Contains(got.Text, "live tokens") {
		t.Errorf("%d mails, the last %q, want a second without the live tokens", len(inbox.Sent()), got.Text)
	}
}

func TestMailRefuses(t *testing.T) {
	m := mailer(t)
	if err := m.Account(t.Context(), "", "ann@example.com", nil); err == nil {
		t.Error("no account: no error")
	}
	if err := m.Account(t.Context(), "ann", "", []limits.Use{at(100)}); !errors.Is(err, mail.ErrInvalid) {
		t.Errorf("no address: %v", err)
	}
	// An address added later still gets its mail.
	m.run(m.account, []step{{0, at(100), "is used up"}})
	if _, err := limits.NewMailer(limits.MailerConfig{}); err == nil {
		t.Error("an empty configuration: no error")
	}
}

func TestDefaultText(t *testing.T) {
	m := mailer(t)
	tokens := at(100)
	tokens.Limit, tokens.What, tokens.Help = "tokens", "live tokens", "revoke one first"
	if err := m.Account(t.Context(), "ann", "ann@example.com", []limits.Use{at(82), tokens, at(3)}); err != nil {
		t.Fatal(err)
	}
	want := mail.Message{To: "ann@example.com", Subject: "Acme: your limit of live tokens is used up, and 1 more",
		Text: "You are at or near a limit in Acme:\n\n- projects: 82 % used. What helps: delete one first.\n- live tokens: 100 % used. What helps: revoke one first.\n" +
			"\nSee it here: https://app.example.com/limits\n"}
	if got, _ := m.inbox.Last(); got != want {
		t.Errorf("mail %+v\nwant %+v", got, want)
	}
	db := at(100)
	db.What, db.Help = "database space", "delete usage nobody needs"
	if err := m.server(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	want = mail.Message{To: "ops@example.com", Subject: "Acme: database space is full",
		Text: "The Acme server is running out of room:\n\n- database space: 100 % used. What helps: delete usage nobody needs.\n\nSee it here: https://app.example.com/operator\n"}
	if got, _ := m.inbox.Last(); got != want {
		t.Errorf("mail %+v\nwant %+v", got, want)
	}
}

type senderFunc func(context.Context, mail.Message) error

func (f senderFunc) Send(ctx context.Context, m mail.Message) error { return f(ctx, m) }

// A request that ends while its mail goes out does not stop the mail.
func TestMailOutlivesItsCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	m, err := limits.NewMailer(limits.MailerConfig{Store: &limitstest.MemMails{}, Product: "Acme", Link: "https://app.example.com/limits",
		Sender: senderFunc(func(ctx context.Context, _ mail.Message) error { cancel(); return ctx.Err() })})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Account(ctx, "ann", "ann@example.com", []limits.Use{at(80)}); err != nil {
		t.Error(err)
	}
}

// Many accounts at their limits do not use the day's mails up, operators are
// still told, and who had to wait is mailed the next day.
func TestMailsPerDay(t *testing.T) {
	m := mailer(t)
	full := []limits.Use{at(100)}
	for i := range 21 {
		err := m.Account(t.Context(), fmt.Sprint("person", i), "ann@example.com", full)
		if i < 20 && err != nil || i == 20 && !errors.Is(err, mail.ErrLimited) {
			t.Fatalf("mail %d: %v", i+1, err)
		}
	}
	if err := m.server(t.Context(), at(100)); err != nil || len(m.inbox.Sent()) != 21 {
		t.Errorf("to operators: %v, %d mails", err, len(m.inbox.Sent()))
	}
	m.clock.at = m.clock.at.Add(24 * time.Hour)
	if err := m.Account(t.Context(), "person20", "ann@example.com", full); err != nil || len(m.inbox.Sent()) != 22 {
		t.Errorf("the next day: %v, %d mails", err, len(m.inbox.Sent()))
	}
	if _, err := limits.NewMailer(limits.MailerConfig{Store: &limitstest.MemMails{}, Sender: m.inbox, Product: "Acme", Link: "/", MailsPerDay: -1}); err == nil {
		t.Error("a negative number: no error")
	}
}
