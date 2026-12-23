// Package feedback files a signed-in person's report (a problem or an idea about the product) in
// the product's Defect Drainer project, through Defect Drainer's intake push v1.
//
// Two ways lead to Sender.Send. In the in-app chat, ToolPropose shows an editable card and the
// person's Send posts it to the product's route (ReadReport). In a connected AI app, ToolSend
// files it directly (ReadDraft, DraftID). Both share one daily limit.
//
// Defect Drainer learns a role and never a person: the reporter is one of the role labels the
// product declared, the idempotency key is hashed (Key), and no field here takes a name, an
// email address, a user id or a code for one. Two reports of one person cannot be linked. Defect
// Drainer gives each report a random code (Row.Reference), and the product finds the person from
// its own row, by that code or by the item's id. A report's pictures lose their metadata and file
// names; what they show is what the person chose to send.
//
// The product owns its table (a Store, checked by feedbacktest.Run), the routes and who may call
// them, the limits' numbers, the redaction, the extra context, the tools' descriptions and all
// text. The token comes from a function, so where it is kept is the product's choice.
package feedback

import (
	"bytes"
	"context"
	"crypto/sha256"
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
	"strconv"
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
	// ErrNotFound: this user has no such report. It is also the answer for another user's.
	ErrNotFound = errors.New("feedback: the user has no such report")
	// ErrClosed: the report's item is resolved or will not be done; offer a new report.
	ErrClosed = errors.New("feedback: the report is closed")
	// ErrFull: the report takes no more additions; offer a new report.
	ErrFull = errors.New("feedback: the report takes no more additions")
	// ErrGone: the report was deleted, or Defect Drainer does not know it as this product's.
	ErrGone = errors.New("feedback: the report is gone")
)

// Status is the HTTP status and error code for an error of ReadReport, ReadDraft, ReadAddition, Send,
// Add, Delete or Summaries; ok is false for any other error, which is the server's own fault (a 500).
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
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound, CodeReportNotFound, true
	case errors.Is(err, ErrClosed):
		return http.StatusConflict, CodeReportClosed, true
	case errors.Is(err, ErrFull):
		return http.StatusConflict, CodeReportFull, true
	case errors.Is(err, ErrGone):
		return http.StatusGone, CodeReportGone, true
	}
	return 0, "", false
}

// Row is a filed report to store. Its text has been through Config.Redact, which may have made it
// longer than the limits.
type Row struct {
	UserID string
	Report Report
	Source string
	// Reference is the code Defect Drainer made for this report and shows beside the role, such as
	// "7K4Q-M2XD"; "" when it gave none, as releases before the codes do. It is a label to look the
	// report up by, never proof of who is asking. Index it, but not as unique.
	Reference string
	// ItemID is the Defect Drainer item (DEF-…); "" for a report that joined another item (Me too),
	// which only a FollowUpStore gets.
	ItemID    string
	CreatedAt time.Time // whole microseconds, as Postgres keeps time
}

// Saved is a stored report.
type Saved struct {
	ID        string // the row's id, as text
	ItemID    string // "" for a report that joined another item
	CreatedAt time.Time
	// Deleted says that the person deleted it (FollowUpStore.Erase): its text is gone.
	Deleted bool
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
	// AdditionsPerDay is how many additions a user may send in 24 hours, default 10, and
	// AdditionsPerReport how many one report takes, default 5.
	AdditionsPerDay, AdditionsPerReport int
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

	defaultAdditionsPerDay    = 10
	defaultAdditionsPerReport = 5

	defaultTimeout = 10 * time.Second
	endedTimeout   = 10 * time.Second
	severity       = "P3"
	maxAnswer      = 1 << 20
)

var (
	productName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	roleLabel   = regexp.MustCompile(`^[A-Za-z][A-Za-z -]{0,31}$`)
	reference   = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`) // no I, L, O or U
	itemID      = regexp.MustCompile(`^DEF-[A-Za-z0-9][A-Za-z0-9._-]{0,120}$`)
)

// Sender sends reports. It is safe for concurrent use.
type Sender[Tx any] struct {
	c      Config[Tx]
	more   FollowUpStore[Tx] // nil when Config.Store is not one
	intake string            // takes a form with pictures; intake + "/json" takes a report without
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
	if c.AdditionsPerDay <= 0 {
		c.AdditionsPerDay = defaultAdditionsPerDay
	}
	if c.AdditionsPerReport <= 0 {
		c.AdditionsPerReport = defaultAdditionsPerReport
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
	more, _ := c.Store.(FollowUpStore[Tx])
	return &Sender[Tx]{
		c:      c,
		more:   more,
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
// A report the person deleted here comes back with Saved.Deleted and no error, so look at Deleted
// before answering that it was sent.
//
// The error is an *Invalid, ErrDailyLimit, ErrProductLimit, ErrNotSent, ErrUnavailable, ErrGone
// (Defect Drainer says that this report was deleted, and the product has no row of it), or an error
// of the store or of the product's functions.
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
	pictures, err := readPictures(files, MaxPictureBytes)
	if err != nil {
		return Saved{}, err
	}
	// A page address can carry a code or a token there.
	if i := strings.IndexAny(r.Route, "?#"); i >= 0 {
		r.Route = r.Route[:i]
	}
	for _, text := range []*string{&r.Title, &r.Details, &r.Route, &r.AppVersion} {
		*text = clean(s.c.Redact(*text))
	}
	if r.Route != "" {
		surface = r.Route
	}

	match := r.MatchID
	r.MatchID = ""
	if s.more == nil {
		match = "" // This Store cannot keep a report without an item.
	}

	var saved Saved
	err = s.locked(ctx, from.UserID, func(ctx context.Context, tx Tx, c *call) error {
		first, filed, err := s.c.Store.Filed(ctx, tx, from.UserID, r.ID)
		if err != nil {
			return err
		}
		if filed {
			saved = first
			return nil
		}
		if c.token == "" {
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
		fields, err := s.fields(ctx, tx, from, surface, r)
		if err != nil {
			return err
		}
		key := Key(s.c.Product, from.UserID, r.ID)
		var item, code string
		if match != "" {
			item, code, err = s.push(ctx, c, key, fields.Clone().Set("match_id", match), pictures)
		}
		if match == "" || errors.Is(err, errMatchGone) { // then nothing was filed: file it as its own
			item, code, err = s.push(ctx, c, key, fields, pictures)
		}
		if err != nil {
			return err
		}
		saved, err = s.c.Store.Save(ctx, tx, Row{UserID: from.UserID, Report: r, Source: from.Source, Reference: code, ItemID: item, CreatedAt: now})
		return err
	})
	if err != nil {
		return Saved{}, err
	}
	return saved, nil
}

// call is one use of the connection, for one user's request.
type call struct {
	token, connection string
	deadline          time.Time // of the transaction it runs in
	revoked           bool      // Defect Drainer refused the token
}

// locked runs fn in the user's Locked, with the connection's token ("" while not connected).
func (s *Sender[Tx]) locked(ctx context.Context, userID string, fn func(ctx context.Context, tx Tx, c *call) error) error {
	// Before the transaction, so that a Token that reads the database does not need a second
	// connection while the first is held.
	token, connection, err := s.c.Token(ctx)
	if err != nil {
		return err
	}
	// One Timeout each to wait for the user's other request, to push, and to store.
	work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*s.c.Timeout)
	defer cancel()
	c := &call{token: token, connection: connection}
	c.deadline, _ = work.Deadline()
	err = s.c.Store.Locked(work, userID, func(ctx context.Context, tx Tx) error { return fn(ctx, tx, c) })
	s.ended(ctx, c)
	return err
}

// ended tells the product that the connection was revoked.
func (s *Sender[Tx]) ended(ctx context.Context, c *call) {
	if !c.revoked || s.c.Ended == nil {
		return
	}
	// Also when the person has gone: the connection has ended for everyone.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), endedTimeout)
	defer cancel()
	s.c.Ended(ctx, c.connection)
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

// fields is what Defect Drainer gets of r, besides the pictures.
func (s *Sender[Tx]) fields(ctx context.Context, tx Tx, from From, surface string, r Report) (*jsjson.Object, error) {
	var version any // null when the client did not say
	if r.AppVersion != "" {
		version = r.AppVersion
	}
	detail := jsjson.NewObject("app", jsjson.NewObject("version", version, "platform", r.Client), "kind", r.Kind)
	if s.c.Context != nil {
		extra, err := s.c.Context(ctx, tx, from.UserID, r)
		if err != nil {
			return nil, err
		}
		if extra != nil {
			for _, k := range extra.Keys() {
				if strings.EqualFold(k, "app") || strings.EqualFold(k, "kind") || strings.EqualFold(k, "user") {
					return nil, errors.New("feedback: Context must not set app, kind or user")
				}
				detail.Set(k, extra.Value(k))
			}
		}
	}
	return jsjson.NewObject(
		"comment", r.Title+"\n\n"+r.Details,
		"kind", r.Kind,
		"severity", severity,
		"client", r.Client,
		"surface", surface,
		"area", s.c.Area,
		"source", from.Source,
		"reporter", from.Reporter,
		"context", detail,
	), nil
}

// encode is fields as JSON, or as a form when there are pictures.
func encode(fields *jsjson.Object, pictures []picture) (contentType string, body []byte, err error) {
	if len(pictures) == 0 {
		body, err = jsjson.Marshal(fields)
		return "application/json", body, err
	}
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for _, k := range fields.Keys() {
		text, isText := fields.Value(k).(string)
		if !isText { // the context
			b, err := jsjson.Marshal(fields.Value(k))
			if err != nil {
				return "", nil, err
			}
			text = string(b)
		}
		if err := w.WriteField(k, text); err != nil {
			return "", nil, err
		}
	}
	for _, p := range pictures {
		part, err := w.CreateFormFile("files", p.name) // Defect Drainer goes by the name's extension
		if err != nil {
			return "", nil, err
		}
		if _, err := part.Write(p.data); err != nil {
			return "", nil, err
		}
	}
	err = w.Close()
	return w.FormDataContentType(), form.Bytes(), err
}

// push files a report and returns its item's id ("" when it joined another item) and its code.
func (s *Sender[Tx]) push(ctx context.Context, c *call, key string, fields *jsjson.Object, pictures []picture) (item, code string, err error) {
	path := "/json"
	if len(pictures) > 0 {
		path = ""
	}
	raw, err := s.post(ctx, c, path, key, fields, pictures)
	if err != nil {
		return "", "", err
	}
	var answer struct {
		Job struct {
			DefectID string `json:"defectId"`
		} `json:"job"`
		Joined    bool `json:"joined"`
		Reference any  `json:"report_ref"` // any: a code of another type must not lose the report
	}
	parsed := json.Unmarshal(raw, &answer) == nil
	item = answer.Job.DefectID
	if parsed && answer.Joined && s.more != nil {
		// Also when this push did not ask to join: an earlier one may have, and its answer was lost.
		item = ""
	} else if !parsed || !itemID.MatchString(item) {
		s.c.Log.Warn("feedback: push answer has no item id")
		return "", "", ErrNotSent
	}
	code, _ = answer.Reference.(string)
	if !reference.MatchString(code) {
		if answer.Reference != nil {
			s.c.Log.Warn("feedback: push answer has a malformed report code")
		}
		code = "" // the report is filed all the same
	}
	return item, code, nil
}

// refusals are the answers that say more than "try later". Any other, such as the 404 of a Defect
// Drainer without the route, is ErrNotSent.
var refusals = map[string]error{
	"409 match_gone":     errMatchGone,
	"409 item_closed":    ErrClosed,
	"409 report_full":    ErrFull,
	"409 report_unknown": ErrGone,
	"410 report_deleted": ErrGone,
}

// post sends fields and pictures to a path under the intake's and returns a 2xx answer. key is the
// Idempotency-Key, "" for none. It logs a status only: an answer may repeat the report, and a
// network error the address.
func (s *Sender[Tx]) post(ctx context.Context, c *call, path, key string, fields *jsjson.Object, pictures []picture) ([]byte, error) {
	if !c.deadline.IsZero() && time.Until(c.deadline) < 2*s.c.Timeout {
		// Too little is left to be sure of storing what comes of it.
		s.c.Log.Warn("feedback: not pushed, the wait for the lock took too long")
		return nil, ErrNotSent
	}
	contentType, body, err := encode(fields, pictures)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.intake+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+c.token)
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := s.client.Do(req)
	if err != nil {
		s.c.Log.Warn("feedback: push failed", "error", "network")
		return nil, ErrNotSent
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, maxAnswer)) // a cut answer does not parse
	switch res.StatusCode {
	case http.StatusOK, http.StatusAccepted: // sent again, or new
		return raw, nil
	case http.StatusCreated:
		if path == additionsPath {
			return raw, nil
		}
	case http.StatusUnauthorized:
		c.revoked = true
		s.c.Log.Warn("feedback: Defect Drainer refused the token", "status", res.StatusCode)
		return nil, ErrUnavailable
	}
	var refused struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &refused)
	if err := refusals[strconv.Itoa(res.StatusCode)+" "+refused.Error]; err != nil {
		return nil, err
	}
	s.c.Log.Warn("feedback: push refused", "status", res.StatusCode)
	return nil, ErrNotSent
}
