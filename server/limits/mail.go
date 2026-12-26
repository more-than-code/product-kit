package limits

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/mail"
	"github.com/more-than-code/product-kit/server/ratelimit"
)

const (
	// rearmPercent is under what use a limit that was mailed about may be mailed about again.
	rearmPercent = 75
	// rearmAfter is how long after a mail it is at the soonest, so that adding and deleting the last of
	// a small limit does not send one each time.
	rearmAfter = 24 * time.Hour
	// remindAfter is when operators are told again of something still Near or Full.
	remindAfter = 7 * 24 * time.Hour
	// retryAfter is how long a mail that did not go out waits.
	retryAfter = time.Hour
	// sendTimeout is for one mail and the record of it.
	sendTimeout = 30 * time.Second
	// mailsPerDay is what all accounts together are mailed in a day, unless the
	// product says otherwise.
	mailsPerDay = 10
)

// Mailed is the record of the last mail about one limit. The zero value is no mail.
type Mailed struct {
	Level Level
	At    time.Time // UTC, whole microseconds, as Postgres keeps it
	// Sent is false while the mail goes out, and stays false when it did not.
	Sent bool
	// Fell is whether use has been under 75 % since, so that the next mail need only wait for its day.
	Fell bool
}

// MailStore keeps one Mailed for each account and limit. The account is "" for the server's own. It
// holds no address. Delete an account's rows with the account.
type MailStore interface {
	// Mailed is the account's records by limit code.
	Mailed(ctx context.Context, account string) (map[string]Mailed, error)
	// Swap replaces the record old with new in one atomic step and reports whether old was still there:
	// of two at once, one gets it. A zero old means there is none yet, and a zero new deletes it.
	Swap(ctx context.Context, account, code string, old, new Mailed) (bool, error)
}

// Notice is what one mail says.
type Notice struct {
	Product string
	Link    string // the page with the limits
	Server  bool   // to operators, about the server itself
	Due     []Use  // each Near or Full, at least one
}

// MailerConfig is what NewMailer needs.
type MailerConfig struct {
	Store  MailStore
	Sender mail.Sender
	// Product is the name the mail starts with.
	Product string
	// Link and ServerLink are the pages with a person's limits and with the server's. ServerLink may be
	// empty where there is no such page.
	Link, ServerLink string
	// Text writes the mail; nil means DefaultText.
	Text func(Notice) (subject, text string)
	// MailsPerDay is how many mails Account sends in a UTC day, to all people
	// together, so that a robot with many accounts cannot use up what the mail
	// provider sends; 0 means 10. One past it goes out later, as one that
	// failed: the error is a mail.ErrLimited. Mails to operators are not
	// counted.
	MailsPerDay int
	// Limiter counts them. Nil counts in this process, which is enough where
	// one process does the mailing; otherwise pass the product's own.
	Limiter *ratelimit.Limiter
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Mailer sends a mail when a limit is Near and another when it is Full. Safe for concurrent use, in
// several instances of a product too.
type Mailer struct {
	c      MailerConfig
	people mail.Sender // c.Sender with the day's share
}

// NewMailer checks the configuration.
func NewMailer(c MailerConfig) (*Mailer, error) {
	if c.Store == nil || c.Sender == nil || c.Product == "" || c.Link == "" {
		return nil, errors.New("limits: a mailer needs a Store, a Sender, a Product and a Link")
	}
	if c.Text == nil {
		c.Text = DefaultText
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.MailsPerDay == 0 {
		c.MailsPerDay = mailsPerDay
	}
	if c.Limiter == nil {
		l, err := ratelimit.New(ratelimit.NewMemStore(1), c.Now)
		if err != nil {
			return nil, err
		}
		c.Limiter = l
	}
	people, err := mail.Limit(c.Sender, c.Limiter, ratelimit.Rule{Kind: "limit-mails", Window: 24 * time.Hour, Limit: c.MailsPerDay})
	if err != nil {
		return nil, err
	}
	return &Mailer{c, people}, nil
}

// Account mails a person about their own limits, from their Summary, when a mail is due: once when a
// limit is Near and once when it is Full, and not again until use has been under 75 %. The same mail
// comes a day after the last at the soonest: one due earlier waits for that, and goes out if use is
// still there. A Daily limit is never mailed about. A mail that did not go out is tried again after an
// hour. Call it on a timer, or after an addition, and only with the account's own address.
func (m *Mailer) Account(ctx context.Context, account, to string, uses []Use) error {
	if account == "" {
		return errors.New("limits: a mail about limits needs an account")
	}
	return m.check(ctx, account, to, uses)
}

// Server mails the operators' address about the server's own limits, from Server.Summary, as Account
// does, and again after 7 days while one is still Near or Full. A Daily one is mailed about when it is
// Full, once a day.
func (m *Mailer) Server(ctx context.Context, to string, uses []Use) error {
	return m.check(ctx, "", to, uses)
}

func (m *Mailer) check(ctx context.Context, account, to string, uses []Use) error {
	if err := (mail.Message{To: to, Subject: "-", Text: "-"}).Valid(); err != nil {
		return err
	}
	records, err := m.c.Store.Mailed(ctx, account)
	if err != nil {
		return err
	}
	now := m.c.Now().UTC().Truncate(time.Microsecond)
	n := Notice{Product: m.c.Product, Link: m.c.Link, Server: account == ""}
	if n.Server {
		n.Link = m.c.ServerLink
	}
	claimed := map[string]Mailed{}
	// A caller that ends now must not leave a claim with no mail.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	for _, u := range uses {
		was := records[u.Limit]
		next, due := after(was, u, n.Server, now)
		if next == was {
			continue
		}
		mine, err := m.c.Store.Swap(ctx, account, u.Limit, was, next)
		if err != nil {
			return err // what is claimed already is tried again after retryAfter
		}
		if mine && due {
			claimed[u.Limit] = next
			n.Due = append(n.Due, u)
		}
	}
	if len(n.Due) == 0 {
		return nil
	}
	subject, text := m.c.Text(n)
	sender := m.people
	if n.Server {
		sender = m.c.Sender
	}
	if err := sender.Send(ctx, mail.Message{To: to, Subject: subject, Text: text}); err != nil {
		return fmt.Errorf("limits: the mail did not go out: %w", err)
	}
	var errs []error // one record that fails must not have the others mailed about again
	for _, u := range n.Due {
		sent := claimed[u.Limit]
		sent.Sent = true
		if _, err := m.c.Store.Swap(ctx, account, u.Limit, claimed[u.Limit], sent); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// after is the record once the use u is looked at, and whether a mail is due.
func after(was Mailed, u Use, server bool, now time.Time) (next Mailed, due bool) {
	mailed := Mailed{Level: u.Level, At: now}
	failed := was != (Mailed{}) && !was.Sent
	switch since := now.Sub(was.At); {
	case failed && since < retryAfter:
		return was, false
	case u.ResetsAt != nil:
		if server && u.Level == Full && (failed || was.At.Before(day(now))) {
			return mailed, true
		}
		return was, false
	case u.Level == Fine:
		if u.Percent >= rearmPercent || was == (Mailed{}) {
			return was, false
		}
		if since >= rearmAfter {
			return Mailed{}, false
		}
		was.Fell = true
		return was, false
	case failed || rank(u.Level) > rank(was.Level) || was.Fell && since >= rearmAfter:
		return mailed, true
	case server && since >= remindAfter:
		if rank(was.Level) > rank(u.Level) {
			mailed.Level = was.Level // it was told of Full, and use never fell far enough to tell it anew
		}
		return mailed, true
	}
	return was, false
}

func rank(l Level) int {
	switch l {
	case Near:
		return 1
	case Full:
		return 2
	}
	return 0
}

// DefaultText is the mail in plain English: what is filling up, how full it is and what would help.
func DefaultText(n Notice) (subject, text string) {
	whose, state := "your limit of ", "nearly used up"
	if n.Server {
		whose, state = "", "nearly full"
	}
	first := n.Due[0]
	for _, u := range n.Due {
		if u.Level == Full {
			first, state = u, map[bool]string{false: "used up", true: "full"}[n.Server]
			break
		}
	}
	subject = n.Product + ": " + whose + first.What + " is " + state
	if len(n.Due) > 1 {
		subject += fmt.Sprintf(", and %d more", len(n.Due)-1)
	}

	var b strings.Builder
	if n.Server {
		fmt.Fprintf(&b, "The %s server is running out of room:\n\n", n.Product)
	} else {
		fmt.Fprintf(&b, "You are at or near a limit in %s:\n\n", n.Product)
	}
	for _, u := range n.Due {
		fmt.Fprintf(&b, "- %s: %d %% used. What helps: %s.\n", u.What, u.Percent, u.Help)
	}
	if n.Link != "" {
		fmt.Fprintf(&b, "\nSee it here: %s\n", n.Link)
	}
	return subject, b.String()
}
