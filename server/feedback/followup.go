package feedback

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/jsjson"
)

// MaxNote is the limit of an addition's note, in UTF-16 units.
const MaxNote = 4000

// MaxAdditionPictureBytes is the limit of one picture of an addition; MaxPictures and
// MaxPicturesBytes hold as well.
const MaxAdditionPictureBytes = 5 << 20

const (
	additionsPath = "/reports/additions"
	maxSummary    = 120             // code points, as Defect Drainer counts them
	checkTimeout  = 5 * time.Second // Defect Drainer gives up after 4
)

var (
	errNoFollowUps = errors.New("feedback: Config.Store is not a FollowUpStore")
	errMatchGone   = errors.New("feedback: the match no longer holds")
)

// FollowUpStore is a Store that can also add to a report, delete one, and hold a report that joined
// another item. Config.Store may be one; Add, Delete and Report.MatchID need it.
// feedbacktest.RunFollowUps checks a real store against these rules.
//
// Its Save stores every Row with an empty ItemID as a report of its own (in Postgres, as NULL in a
// unique column). Its Filed and Sent go on finding and counting an erased report, and Filed says
// that it is Deleted: a late retry must not file it again, and deleting must not refill the limit.
type FollowUpStore[Tx any] interface {
	Store[Tx]

	// Added returns the CreatedAt of this addition to the user's report, or ok false.
	Added(ctx context.Context, tx Tx, userID, reportID, additionID string) (at time.Time, ok bool, err error)

	// CountAdded counts the additions to the user's report, of any age, and the user's additions to
	// all reports with CreatedAt at or after since. Those of erased reports count.
	CountAdded(ctx context.Context, tx Tx, userID, reportID string, since time.Time) (report, user int, err error)

	// SaveAddition stores a. Its report is stored, and is the user's.
	SaveAddition(ctx context.Context, tx Tx, a AdditionRow) error

	// Erase removes the person's words from the user's report and its additions: the title, the
	// details, the route and every note, and whatever else the product kept with them, such as
	// picture references. The rows stay, without them.
	Erase(ctx context.Context, tx Tx, userID, reportID string) error
}

// Addition is what a person adds to a report they sent: a note, pictures, or both.
type Addition struct {
	// ID is a UUID made once per addition. Sending the same one again adds nothing.
	ID string
	// ReportID is the Report.ID of the report. The product takes it from its own row.
	ReportID string
	Note     string // may be empty when there are pictures
}

// AdditionRow is an addition that Defect Drainer took. Its note has been through Config.Redact.
type AdditionRow struct {
	UserID string
	Addition
	Pictures  int       // how many went with it
	CreatedAt time.Time // whole microseconds
}

func (a *Addition) fields() []field {
	return []field{
		{"addition_id", CodeInvalidAdditionID, &a.ID, false, func(s string) bool { return uuid.MatchString(strings.ToLower(s)) }},
		{"note", CodeInvalidNote, &a.Note, true, func(s string) bool { return jsjson.Len16(s) <= MaxNote }},
	}
}

// ReadAddition reads an addition route's JSON body {addition_id, note?}, as ReadReport does. The
// product sets ReportID from the row its route names. The error is an *Invalid.
func ReadAddition(body any) (Addition, error) {
	var a Addition
	if err := read(body, a.fields()); err != nil {
		return Addition{}, err
	}
	a.ID = strings.ToLower(a.ID)
	return a, nil
}

// Add sends a and up to MaxPictures files to the item of the user's report a.ReportID, cleaned as a
// report is, and stores it. It returns when it was stored first: sending a stored a.ID again adds
// nothing. Like Send it finishes when ctx is cancelled, and stores nothing unless Defect Drainer
// took it.
//
// The error is one of Send's, ErrNotFound, ErrClosed, ErrFull or ErrGone. After ErrNotSent the same
// addition can be sent again.
func (s *Sender[Tx]) Add(ctx context.Context, userID string, a Addition, files [][]byte) (time.Time, error) {
	if s.more == nil {
		return time.Time{}, errNoFollowUps
	}
	if userID == "" {
		return time.Time{}, errors.New("feedback: an addition needs a user")
	}
	for _, f := range a.fields() {
		if err := f.check(); err != nil {
			return time.Time{}, err
		}
	}
	a.ID, a.ReportID = strings.ToLower(a.ID), strings.ToLower(a.ReportID)
	pictures, err := readPictures(files, MaxAdditionPictureBytes)
	if err != nil {
		return time.Time{}, err
	}
	// Cut: redaction can make a text longer, and Defect Drainer refuses a note over the limit.
	a.Note = cut(clean(s.c.Redact(a.Note)), MaxNote)
	if a.Note == "" && len(pictures) == 0 {
		return time.Time{}, &Invalid{CodeInvalidNote}
	}

	var at time.Time
	err = s.locked(ctx, userID, func(ctx context.Context, tx Tx, c *call) error {
		if err := s.open(ctx, tx, userID, a.ReportID); err != nil {
			return err
		}
		first, added, err := s.more.Added(ctx, tx, userID, a.ReportID, a.ID)
		if err != nil {
			return err
		}
		if added {
			at = first
			return nil
		}
		if c.token == "" {
			return ErrUnavailable
		}
		now := s.c.Now().Truncate(time.Microsecond)
		report, user, err := s.more.CountAdded(ctx, tx, userID, a.ReportID, now.Add(-window))
		switch {
		case err != nil:
			return err
		case report >= s.c.AdditionsPerReport:
			return ErrFull
		case user >= s.c.AdditionsPerDay:
			return ErrDailyLimit
		}
		fields := jsjson.NewObject("report_key", Key(s.c.Product, userID, a.ReportID), "note", a.Note)
		// The "/" keeps an addition's key apart from every report's.
		raw, err := s.post(ctx, c, additionsPath, Key(s.c.Product, userID, a.ReportID+"/"+a.ID), fields, pictures)
		if err != nil {
			return err
		}
		var answer struct{ Addition *struct{} }
		if json.Unmarshal(raw, &answer) != nil || answer.Addition == nil {
			s.c.Log.Warn("feedback: addition answer has no addition")
			return ErrNotSent
		}
		at = now
		return s.more.SaveAddition(ctx, tx, AdditionRow{UserID: userID, Addition: a, Pictures: len(pictures), CreatedAt: now})
	})
	if err != nil {
		return time.Time{}, err
	}
	return at, nil
}

// open is nil when the user has this report and did not delete it.
func (s *Sender[Tx]) open(ctx context.Context, tx Tx, userID, reportID string) error {
	saved, filed, err := s.c.Store.Filed(ctx, tx, userID, reportID)
	switch {
	case err != nil:
		return err
	case !filed:
		return ErrNotFound
	case saved.Deleted:
		return ErrGone
	}
	return nil
}

// Deletion is what became of a deleted report's item in Defect Drainer.
type Deletion string

const (
	// Removed: the whole item is gone, because nobody had started on it or a member had deleted it.
	Removed Deletion = "removed"
	// Erased: the item stays without the person's words and pictures, marked as removed by its
	// reporter. The item's number, a fix that was already made and backups can still hold some.
	Erased Deletion = "erased"
)

// Delete deletes the user's report in Defect Drainer and then erases it in the store. Deleting it
// again answers "" and does nothing.
//
// The error is ErrNotFound, ErrNotSent, ErrUnavailable, ErrGone, or an error of the store or of
// Token, and the stored report has not changed. After ErrNotSent and ErrUnavailable the product
// says that it is deleting and tries again later. ErrGone will not pass: Defect Drainer has no such
// report of this product, mostly because the product is now connected to another project. (An item
// that a member there deleted is Removed.) The product's copy is still there: to erase it as well, call
// the Store's Erase inside its Locked.
func (s *Sender[Tx]) Delete(ctx context.Context, userID, reportID string) (Deletion, error) {
	if s.more == nil {
		return "", errNoFollowUps
	}
	reportID = strings.ToLower(reportID)
	var result Deletion
	err := s.locked(ctx, userID, func(ctx context.Context, tx Tx, c *call) error {
		saved, filed, err := s.c.Store.Filed(ctx, tx, userID, reportID)
		switch {
		case err != nil:
			return err
		case !filed:
			return ErrNotFound
		case saved.Deleted:
			return nil
		case c.token == "":
			return ErrUnavailable
		}
		raw, err := s.post(ctx, c, "/reports/delete", "", jsjson.NewObject("report_key", Key(s.c.Product, userID, reportID)), nil)
		if err != nil {
			return err
		}
		var answer struct {
			Result Deletion `json:"result"`
		}
		if json.Unmarshal(raw, &answer) != nil || (answer.Result != Removed && answer.Result != Erased) {
			s.c.Log.Warn("feedback: delete answer has no result")
			return ErrNotSent
		}
		result = answer.Result
		return s.more.Erase(ctx, tx, userID, reportID)
	})
	if err != nil {
		return "", err
	}
	return result, nil
}

// Match is a similar item that is already open. The zero Match is none.
type Match struct {
	// ID goes into Report.MatchID when the person chooses "Me too". It works for a day. Give it to
	// the person it was found for only.
	ID string
	// Summary is the item's one line that the product's owner approved for others to read, or "".
	Summary string
}

// Check asks Defect Drainer whether something like d is already open, before the person sends it. d
// is redacted as a report is. It needs the connection's scope "intake:check". It answers within 5
// seconds, and every failure is no match: a check never stops a report. The answer can be wrong, so
// the card keeps its Send.
//
// The product limits how often one user may ask (server/ratelimit, 20 a day), so that nobody can
// fish for what exists.
func (s *Sender[Tx]) Check(ctx context.Context, d Draft) Match {
	for _, f := range d.fields() {
		if f.check() != nil {
			return Match{}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	token, connection, err := s.c.Token(ctx)
	if err != nil || token == "" {
		return Match{}
	}
	c := &call{token: token, connection: connection}
	raw, err := s.post(ctx, c, "/check", "", jsjson.NewObject(
		"kind", d.Kind, "title", cut(clean(s.c.Redact(d.Title)), MaxTitle), "details", cut(clean(s.c.Redact(d.Details)), MaxDetails),
	), nil)
	s.ended(ctx, c)
	if err != nil {
		return Match{}
	}
	var answer struct {
		Match   string `json:"match"`
		ID      string `json:"match_id"`
		Summary string `json:"summary"`
	}
	if json.Unmarshal(raw, &answer) != nil || !matchID.MatchString(answer.ID) {
		return Match{}
	}
	switch answer.Match {
	case "exists":
		return Match{ID: answer.ID}
	case "summary":
		line := []rune(lineBreaks.ReplaceAllString(clean(answer.Summary), " "))
		return Match{ID: answer.ID, Summary: string(line[:min(len(line), maxSummary)])}
	}
	return Match{}
}
