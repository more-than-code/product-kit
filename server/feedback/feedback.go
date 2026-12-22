// Package feedback files a signed-in person's report (a problem or an idea about the product) in
// the product's Defect Drainer project, through Defect Drainer's intake push v1.
//
// Two ways lead to Sender.Send. In the in-app chat, ToolPropose shows an editable card and the
// person's Send posts it to the product's route (ReadReport). In a connected AI app, ToolSend
// files it directly (ReadDraft, DraftID). Both share one daily limit.
//
// Defect Drainer learns a role and never a person: the reporter is one of the role labels the
// product declared, the idempotency key is hashed (Key), and no field here takes a name, an
// email address or a user id. Each report carries a code of its own (Reference), so two reports of
// one person cannot be linked. The product finds the person from its own row, by that code or by
// the item's id. A report's pictures lose their metadata and file names; what they show is what the
// person chose to send.
//
// The product owns its table (a Store, checked by feedbacktest.Run), the routes and who may call
// them, the limits' numbers, the redaction, the extra context, the tools' descriptions and all
// text. The token comes from a function, so where it is kept is the product's choice.
package feedback

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/jsjson"
)

// Errors of Send, besides *Invalid. Status maps them to a route's answer.
var (
	ErrDailyLimit   = errors.New("feedback: the user reached the daily limit")
	ErrProductLimit = errors.New("feedback: the product reached its daily limit")
	ErrNotSent      = errors.New("feedback: Defect Drainer did not take the report")
	ErrUnavailable  = errors.New("feedback: not connected to Defect Drainer")
)

// Status is the HTTP status and error code for an error of ReadReport, ReadDraft or Send; ok is
// false for any other error, which is the server's own fault (a 500).
func Status(err error) (status int, code string, ok bool) {
	var invalid *Invalid
	switch {
	case errors.As(err, &invalid):
		return http.StatusBadRequest, invalid.Code, true
	case errors.Is(err, ErrDailyLimit):
		return http.StatusTooManyRequests, CodeRateLimited, true
	case errors.Is(err, ErrNotSent):
		return http.StatusBadGateway, CodeNotSent, true
	case errors.Is(err, ErrUnavailable), errors.Is(err, ErrProductLimit):
		return http.StatusServiceUnavailable, CodeUnavailable, true
	}
	return 0, "", false
}

// Row is a filed report to store. Its text has been through Config.Redact, which may have made it
// longer than the limits.
type Row struct {
	UserID string
	Report Report
	Source string
	// Reference is the code Defect Drainer shows with this report. Store it with an index, not a
	// unique one: two reports can have the same code, however rarely.
	Reference string
	// ItemID is the Defect Drainer item (DEF-…).
	ItemID    string
	CreatedAt time.Time // whole microseconds, as Postgres keeps time
}

// Saved is a stored report.
type Saved struct {
	ID        string // the row's id, as text
	ItemID    string
	CreatedAt time.Time
}

// Store is the product's storage: its table and its SQL. Tx is the product's transaction type
// (pgx.Tx). feedbacktest.Run checks a real store against these rules.
type Store[Tx any] interface {
	// Locked runs fn once in a transaction, and no two Locked of the same user overlap (an
	// advisory transaction lock, or the user's row FOR UPDATE); other users do not wait. fn
	// returned nil: commit. fn returned an error: roll back and return that error. A panic in fn
	// rolls back and continues up. fn includes the push, so the transaction can stay open for
	// Config.Timeout. Begin, commit and wait for the lock with ctx: it ends by itself, and not when
	// the person goes away.
	Locked(ctx context.Context, userID string, fn func(ctx context.Context, tx Tx) error) error

	// Filed returns the user's report with this Report.ID, of any age, or ok false.
	Filed(ctx context.Context, tx Tx, userID, reportID string) (saved Saved, ok bool, err error)

	// Sent counts the reports with CreatedAt at or after since: the user's, and everyone's.
	Sent(ctx context.Context, tx Tx, userID string, since time.Time) (user, all int, err error)

	// Save stores r and returns it as stored. When the user already has a report with r.ItemID (one
	// stored before the table held report ids) it stores nothing and returns that one.
	Save(ctx context.Context, tx Tx, r Row) (Saved, error)
}

// Config is what a product decides. Required, unless it says otherwise.
type Config[Tx any] struct {
	Store Store[Tx]
	// Product is the product's short name (lower-case letters, digits and hyphens). It starts
	// every idempotency key; changing it lets an earlier report be filed twice.
	Product string
	// URL is Defect Drainer's API address, without a path. https; http only on loopback.
	URL string
	// Token returns the intake token and an id for the connection it belongs to, which is no
	// secret; secret "" while the product is not connected.
	Token func(ctx context.Context) (secret, id string, err error)
	// Ended is told that Defect Drainer refused the token of connection id (401): it was revoked.
	// The product marks that connection as ended, not a newer one, and stops offering reports. It
	// runs after Send's transaction. Optional.
	Ended func(ctx context.Context, id string)
	// Reporters are the role labels a report may carry, such as "learner" and "tester". Letters,
	// spaces and hyphens only: a label names a role, never a person.
	Reporters []string
	// Sources are the ways in, such as "tutored-pip" and "tutored-mcp", each with the surface to
	// name when the report has no route.
	Sources map[string]string
	// Area is the item's area, such as "learner-report".
	Area string
	// Redact scrubs a text before it is sent or stored. It is called for the title, the details,
	// the route and the app version. The route has lost its query and fragment by then; a code or
	// an id inside the path is Redact's to find.
	Redact func(string) string
	// Context adds technical detail the product already holds, such as the user's recent server
	// errors, after "app" and "kind". The product redacts it itself, and it must not name or
	// number the user. The keys "app", "kind" and "user" are refused. Optional.
	Context func(ctx context.Context, tx Tx, userID string, r Report) (*jsjson.Object, error)
	// ProductLimit is how many reports the whole product sends in 24 hours; default 200. Sends of
	// different users at the same moment can pass it by a few.
	ProductLimit int
	// Timeout is of the push; default 10 s. Give it more when reports carry large pictures.
	Timeout time.Duration
	Log     *slog.Logger     // default slog.Default(). Never told a report, a user or a token.
	Now     func() time.Time // default time.Now
}

const (
	window              = 24 * time.Hour
	defaultProductLimit = 200
	defaultTimeout      = 10 * time.Second
	endedTimeout        = 10 * time.Second
	severity            = "P3"
	maxAnswer           = 1 << 20
)

var (
	productName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	roleLabel   = regexp.MustCompile(`^[A-Za-z][A-Za-z -]{0,31}$`)
	itemID      = regexp.MustCompile(`^DEF-[A-Za-z0-9][A-Za-z0-9._-]{0,120}$`)
)

// Sender sends reports. It is safe for concurrent use.
type Sender[Tx any] struct {
	c      Config[Tx]
	intake string // takes a form with pictures; intake + "/json" takes a report without
	client *http.Client
}

// New checks c, so a mistake stops the server at start.
func New[Tx any](c Config[Tx]) (*Sender[Tx], error) {
	u, err := url.Parse(c.URL)
	switch {
	case c.Store == nil || c.Token == nil || c.Redact == nil || c.Area == "":
		return nil, errors.New("feedback: Store, Token, Redact and Area are required")
	case !productName.MatchString(c.Product):
		return nil, errors.New("feedback: Product must be a short lower-case name")
	case err != nil || u.Host == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))):
		return nil, errors.New("feedback: URL must be an https address without a path")
	case len(c.Reporters) == 0 || len(c.Sources) == 0:
		return nil, errors.New("feedback: Reporters and Sources are required")
	}
	for _, label := range c.Reporters {
		if !roleLabel.MatchString(label) {
			return nil, errors.New("feedback: a reporter is a role label: letters, spaces and hyphens only")
		}
	}
	for name, surface := range c.Sources {
		if name == "" || surface == "" {
			return nil, errors.New("feedback: a source needs a name and a surface")
		}
	}
	if c.ProductLimit <= 0 {
		c.ProductLimit = defaultProductLimit
	}
	if c.Timeout <= 0 {
		c.Timeout = defaultTimeout
	}
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Sender[Tx]{
		c:      c,
		intake: u.Scheme + "://" + u.Host + "/api/intake",
		client: &http.Client{
			Timeout: c.Timeout,
			// A redirect would carry the report somewhere else: it is an answer, not followed.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// From is who sends a report and how.
type From struct {
	// UserID is the signed-in user. It stays in the product: it scopes the lock, the limit and the
	// row, and goes into Key's hash.
	UserID string
	// Reporter is one of Config.Reporters.
	Reporter string
	// Source is one of Config.Sources.
	Source string
	// DailyLimit is how many reports this user may send in 24 hours, over all sources. 0 is none.
	DailyLimit int
}

// Send files r and stores it. Sending a stored r.ID again returns the first row, also at a limit or
// while not connected, and pushes nothing. Nothing is stored unless Defect Drainer took the report;
// when Send fails after that (the database, a lost answer), sending it again finds the same item.
//
// Once started, Send finishes when ctx is cancelled: a person who closes the connection after the
// push must not leave a report that is filed but neither stored nor counted.
//
// The error is an *Invalid, ErrDailyLimit, ErrProductLimit, ErrNotSent, ErrUnavailable, or an
// error of the store or of the product's functions.
func (s *Sender[Tx]) Send(ctx context.Context, from From, r Report) (Saved, error) {
	return s.SendWithPictures(ctx, from, r, nil)
}

// SendWithPictures is Send with up to MaxPictures PNG, JPEG or WebP files, in the order to show them.
// With none it is Send. The product reads them from its own storage once it has checked that they
// belong to this user. They are sent without their metadata (place, time, device) and without a file
// name of the person's, and they are not in the Row: whether to keep them is the product's choice.
//
// They belong to the report's first push: sent again under the same r.ID, a report keeps the
// pictures Defect Drainer took then.
func (s *Sender[Tx]) SendWithPictures(ctx context.Context, from From, r Report, files [][]byte) (Saved, error) {
	surface, known := s.c.Sources[from.Source]
	switch {
	case from.UserID == "":
		return Saved{}, errors.New("feedback: a report needs a user")
	case !s.declared(from.Reporter):
		return Saved{}, errors.New("feedback: the reporter is not one of the declared role labels")
	case !known:
		return Saved{}, errors.New("feedback: the source is not one of the declared ones")
	}
	r, err := r.checked()
	if err != nil {
		return Saved{}, err
	}
	pictures, err := readPictures(files)
	if err != nil {
		return Saved{}, err
	}
	// A page address can carry a code or a token there.
	if i := strings.IndexAny(r.Route, "?#"); i >= 0 {
		r.Route = r.Route[:i]
	}
	// Before the transaction, so that a Token that reads the database does not need a second
	// connection while the first is held.
	token, connection, err := s.c.Token(ctx)
	if err != nil {
		return Saved{}, err
	}
	for _, text := range []*string{&r.Title, &r.Details, &r.Route, &r.AppVersion} {
		*text = clean(s.c.Redact(*text))
	}
	if r.Route != "" {
		surface = r.Route
	}

	// One Timeout each to wait for the user's other report, to push, and to store.
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*s.c.Timeout)
	defer cancel()
	deadline, _ := work.Deadline()

	var saved Saved
	revoked := false
	err = s.c.Store.Locked(work, from.UserID, func(ctx context.Context, tx Tx) error {
		first, filed, err := s.c.Store.Filed(ctx, tx, from.UserID, r.ID)
		if err != nil {
			return err
		}
		if filed {
			saved = first
			return nil
		}
		if token == "" {
			return ErrUnavailable
		}
		now := s.c.Now().Truncate(time.Microsecond)
		user, all, err := s.c.Store.Sent(ctx, tx, from.UserID, now.Add(-window))
		if err != nil {
			return err
		}
		if user >= from.DailyLimit {
			return ErrDailyLimit
		}
		if all >= s.c.ProductLimit {
			s.c.Log.Warn("feedback: the product's daily limit is reached", "limit", s.c.ProductLimit)
			return ErrProductLimit
		}
		path, contentType, body, err := s.body(ctx, tx, from, surface, r, pictures)
		if err != nil {
			return err
		}
		if time.Until(deadline) < 2*s.c.Timeout {
			// Too little is left to be sure of storing it.
			s.c.Log.Warn("feedback: not pushed, the wait for the lock took too long")
			return ErrNotSent
		}
		item, status, err := s.push(ctx, path, token, Key(s.c.Product, from.UserID, r.ID), contentType, body)
		if err != nil {
			revoked = status == http.StatusUnauthorized
			return err
		}
		saved, err = s.c.Store.Save(ctx, tx, Row{
			UserID: from.UserID, Report: r, Source: from.Source, Reference: Reference(from.UserID, r.ID), ItemID: item, CreatedAt: now,
		})
		return err
	})
	if revoked && s.c.Ended != nil {
		// Also when the person has gone: the connection has ended for everyone.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), endedTimeout)
		defer cancel()
		s.c.Ended(ctx, connection)
	}
	if err != nil {
		return Saved{}, err
	}
	return saved, nil
}

func (s *Sender[Tx]) declared(reporter string) bool {
	for _, label := range s.c.Reporters {
		if label == reporter {
			return true
		}
	}
	return false
}

// Key is the Idempotency-Key of a user's report: the product's name and a SHA-256 over the user id
// and the report id. The user id cannot be read or guessed from it as long as the report id is
// random (a card's UUID) or keyed (DraftID). Two users who send the same report id file two items.
func Key(product, userID, reportID string) string {
	sum := sha256.Sum256([]byte(userID + "\x00" + reportID))
	return product + ":" + hex.EncodeToString(sum[:])
}

// crockford is base32 without the letters that read as a digit or as each other.
var crockford = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// Reference is the code of a user's report that Defect Drainer shows beside the role, such as
// "7K4Q-M2XD": only the product can turn it back into a person. It is 40 bits of a hash over the
// user id and the report id, so sending the report again gives the same code, and it says nothing
// about either for the reason Key gives. The product can work it out for a report stored before the
// table held references. It is a label to look up, never proof of who is asking.
func Reference(userID, reportID string) string {
	sum := sha256.Sum256([]byte("feedback.Reference\x00" + userID + "\x00" + reportID))
	code := crockford.EncodeToString(sum[:5])
	return code[:4] + "-" + code[4:]
}

// body is the request for r: JSON, or a form when it has pictures.
func (s *Sender[Tx]) body(ctx context.Context, tx Tx, from From, surface string, r Report, pictures []picture) (path, contentType string, body []byte, err error) {
	var version any // null when the client did not say
	if r.AppVersion != "" {
		version = r.AppVersion
	}
	detail := jsjson.NewObject("app", jsjson.NewObject("version", version, "platform", r.Client), "kind", r.Kind)
	if s.c.Context != nil {
		extra, err := s.c.Context(ctx, tx, from.UserID, r)
		if err != nil {
			return "", "", nil, err
		}
		if extra != nil {
			for _, k := range extra.Keys() {
				if strings.EqualFold(k, "app") || strings.EqualFold(k, "kind") || strings.EqualFold(k, "user") {
					return "", "", nil, errors.New("feedback: Context must not set app, kind or user")
				}
				detail.Set(k, extra.Value(k))
			}
		}
	}
	fields := jsjson.NewObject(
		"comment", r.Title+"\n\n"+r.Details,
		"kind", r.Kind,
		"severity", severity,
		"client", r.Client,
		"surface", surface,
		"area", s.c.Area,
		"source", from.Source,
		"reporter", from.Reporter,
		"reference", Reference(from.UserID, r.ID),
		"context", detail,
	)
	if len(pictures) == 0 {
		body, err = jsjson.Marshal(fields)
		return "/json", "application/json", body, err
	}
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for _, k := range fields.Keys() {
		text, isText := fields.Value(k).(string)
		if !isText { // the context
			b, err := jsjson.Marshal(fields.Value(k))
			if err != nil {
				return "", "", nil, err
			}
			text = string(b)
		}
		if err := w.WriteField(k, text); err != nil {
			return "", "", nil, err
		}
	}
	for _, p := range pictures {
		part, err := w.CreateFormFile("files", p.name) // Defect Drainer goes by the name's extension
		if err != nil {
			return "", "", nil, err
		}
		if _, err := part.Write(p.data); err != nil {
			return "", "", nil, err
		}
	}
	err = w.Close()
	return "", w.FormDataContentType(), form.Bytes(), err
}

// push posts the report and returns the item's id. It logs a status only: an answer may repeat the
// report, and a network error the address.
func (s *Sender[Tx]) push(ctx context.Context, path, token, key, contentType string, body []byte) (item string, status int, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.intake+path, bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", key)
	res, err := s.client.Do(req)
	if err != nil {
		s.c.Log.Warn("feedback: push failed", "error", "network")
		return "", 0, ErrNotSent
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK, http.StatusAccepted: // sent again, or new
	case http.StatusUnauthorized:
		s.c.Log.Warn("feedback: Defect Drainer refused the token", "status", res.StatusCode)
		return "", res.StatusCode, ErrUnavailable
	default:
		s.c.Log.Warn("feedback: push refused", "status", res.StatusCode)
		return "", res.StatusCode, ErrNotSent
	}
	var answer struct {
		Job struct {
			DefectID string `json:"defectId"`
		} `json:"job"`
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, maxAnswer)) // a cut answer does not parse
	if json.Unmarshal(raw, &answer) != nil || !itemID.MatchString(answer.Job.DefectID) {
		s.c.Log.Warn("feedback: push answer has no item id", "status", res.StatusCode)
		return "", res.StatusCode, ErrNotSent
	}
	return answer.Job.DefectID, res.StatusCode, nil
}
