// Package settings is a server's own settings that its owner may change on a page: a list with each
// one's kind, unit, default, least and most, which of its values counts, and a checked save.
//
// A setting can have a value in three places: saved on the page, in the server's environment, and the
// default in the list. Which one counts is its Order, the same in every product. A change is in use
// without a restart, unless the setting says otherwise.
//
// The list, the table and its SQL (a Store, checked by settingstest.Run), who may open the page, the
// audit row and the words are the product's. Secrets are never read or saved here: the page only says
// whether one is set.
package settings

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// Order says which of a setting's values counts.
type Order string

const (
	// SavedWins: the saved value, then the environment, then the default. The order to use, unless one
	// of the others fits.
	SavedWins Order = ""
	// ServerWins: the environment, then the saved value, then the default. While the environment sets it, it
	// can't be changed on the page. For what whoever runs the host must be able to hold in place.
	ServerWins Order = "server_wins"
	// ServerOnly: the environment, then the default. For what is needed before the database can be read,
	// and for what protects the server. The page shows it only.
	ServerOnly Order = "server_only"
)

// Effect says when a changed value is in use.
type Effect string

const (
	// Now: at once here, and in the product's other processes when they read next (Run).
	Now Effect = ""
	// Restart: when the server starts next.
	Restart Effect = "restart"
	// Elsewhere: when another program asks next. The product says in View.InUse what that one uses.
	Elsewhere Effect = "elsewhere"
)

// Setting is one entry of the list.
type Setting struct {
	// Key names it in the table and in answers, such as "chat.day_usd": never change one.
	Key string
	// Section is the page it stands on, such as "chats".
	Section string
	Kind    Kind
	// Env is the environment variable's name; "" is a setting without one.
	Env string
	// Default is the value when nothing else sets it, written as a person would (Kind). "" is no limit for
	// an Optional number, off for a Switch, and not set for a Text or a ServerOnly setting.
	Default string
	Order   Order
	Effect  Effect
	// Optional lets a number be None: no limit.
	Optional bool
	// Min and Max are the least and the most: micro-USD, a count or seconds. Max 0 is the kind's own most.
	Min, Max int64
	// Zero allows 0, which is refused without it. The page's words say what 0 does, such as "stops the chats".
	Zero bool
	// Choices are a Choice's values.
	Choices []string
	// Valid refuses a Text that the product can't use. Its error is not shown.
	Valid func(text string) error
}

// Saved is one row of the product's table.
type Saved struct {
	Key, Value string
	// At is when it was saved.
	At time.Time
}

// Write is one change of the table.
type Write struct {
	Key string
	// Old is the saved text as it was read, nil for no row. New is the text to save, nil to delete the row.
	Old, New *string
}

// Store is the product's table: one row for each saved setting.
type Store interface {
	// Saved reads every row.
	Saved(ctx context.Context) ([]Saved, error)
	// Save makes all the writes in one transaction, or none. When a row is not as Old says it changes
	// nothing and answers ErrChanged. The keys come in order. by is who saved, as the product passed it to
	// Settings.Save; the product's audit row belongs in the same transaction.
	Save(ctx context.Context, by string, at time.Time, writes []Write) error
}

// The refusal codes, the same in every product.
const (
	CodeInvalid = "invalid_settings" // 400, with "fields"
	CodeChanged = "settings_changed" // 409: someone saved in the meantime
)

// The codes of one field. A product's Check may add its own.
const (
	FieldUnknown  = "unknown"    // no such setting in this section
	FieldLocked   = "locked"     // it can't be changed on the page
	FieldInvalid  = "invalid"    // not a value of its kind
	FieldTooSmall = "too_small"  // under Min
	FieldTooLarge = "too_large"  // over Max
	FieldNoLimit  = "needs_some" // None, and it is not Optional
)

// ErrChanged: a saved value is no longer as the page showed it, so nothing was saved.
var ErrChanged = errors.New("settings: someone changed this in the meantime; read it again")

// Field is one setting that was refused, and why.
type Field struct {
	Key  string `json:"key"`
	Code string `json:"code"`
}

// Refused is a save with values that can't be used. Nothing was saved.
type Refused struct{ Fields []Field }

// Refuse is a Refused for one setting, for a product's Check.
func Refuse(key, code string) *Refused { return &Refused{Fields: []Field{{key, code}}} }

func (r *Refused) Error() string {
	parts := make([]string, len(r.Fields))
	for i, f := range r.Fields {
		parts[i] = f.Key + " " + f.Code
	}
	return "settings: refused: " + strings.Join(parts, ", ")
}

// Status is the HTTP status, the error code and its extra members for a refusal of this package; ok is
// false for any other error, which is the server's own fault (a 500).
func Status(err error) (status int, code string, fields map[string]any, ok bool) {
	var r *Refused
	switch {
	case errors.As(err, &r):
		return http.StatusBadRequest, CodeInvalid, map[string]any{"fields": r.Fields}, true
	case errors.Is(err, ErrChanged):
		return http.StatusConflict, CodeChanged, nil, true
	}
	return 0, "", nil, false
}

// Config is what New needs.
type Config struct {
	// Settings is the list, in the order of the page.
	Settings []Setting
	Store    Store
	// Getenv reads the environment; nil means os.Getenv. A product that takes a variable from a file, or
	// that once read a value differently, does it here. "" is not set.
	Getenv func(name string) string
	// Check refuses values that don't fit each other, or that something running can't use, before they are
	// saved. It gets every setting as it would be after the save; answer Refuse. Optional.
	Check func(Values) error
	// OnChange hears which settings have another value in use, after a read or a save, and passes it on to
	// what holds a copy, such as a guardrail.Budget. The first read that works names them all, so a copy needs
	// no other start. One call at a time; it must not call Load, Section or Save. Optional.
	OnChange func(v Values, keys []string)
	// Logger gets a line when a saved value is not used or a variable is overridden: names, never values.
	// nil means slog.Default.
	Logger *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Settings is a product's list with its values. Safe for concurrent use.
type Settings struct {
	c     Config
	list  []Setting
	byKey map[string]*Setting
	env   map[string]string // the parsed variables by key; only what is set
	isSet map[string]bool   // the secrets that are set

	// change is held by one read or save at a time.
	change  chan struct{}
	started bool // the first Load is over, so the Restart values are fixed
	told    bool // OnChange has heard every value once
	noted   map[string]string

	mu     sync.RWMutex
	saved  map[string]Saved
	next   map[string]string // what counts now, by Order
	in     map[string]string // what is in use: next, but a Restart setting's from the start
	source map[string]Source
}

// New checks the list and reads the environment, once. An error is a mistake in the list, or a variable
// with a value that can't be used; it names the variable and never the value. Stop the start on it.
//
// Until the first Load, Values answers from the environment and the defaults.
func New(c Config) (*Settings, error) {
	if c.Getenv == nil {
		c.Getenv = os.Getenv
	}
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	s := &Settings{
		c: c, list: slices.Clone(c.Settings), byKey: map[string]*Setting{}, env: map[string]string{}, isSet: map[string]bool{},
		change: make(chan struct{}, 1), noted: map[string]string{}, saved: map[string]Saved{},
	}
	if len(s.list) == 0 || c.Store == nil {
		return nil, errors.New("settings: New needs a list and a Store")
	}
	envs := map[string]bool{}
	for i := range s.list {
		d := &s.list[i]
		if s.byKey[d.Key] != nil {
			return nil, fmt.Errorf("settings: %q is in the list twice", d.Key)
		}
		if d.Env != "" && envs[d.Env] {
			return nil, fmt.Errorf("settings: %s belongs to two settings", d.Env)
		}
		if err := d.check(); err != nil {
			return nil, err
		}
		s.byKey[d.Key], envs[d.Env] = d, true
		if d.Env == "" {
			continue
		}
		text := c.Getenv(d.Env)
		if d.Kind == Secret {
			s.isSet[d.Key] = text != ""
		} else if strings.TrimSpace(text) != "" {
			v, code := d.parse(text)
			if code != "" {
				return nil, fmt.Errorf("settings: %s can't be used (%s): it takes %s", d.Env, code, d.takes())
			}
			s.env[d.Key] = v
		}
	}
	s.next, s.source = s.resolve(s.saved)
	s.in = s.next
	return s, nil
}

// Values is what is in use now. It reads memory only.
func (s *Settings) Values() Values {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Values{s.byKey, s.in}
}

// Load reads the saved values. Call it at start, before anything uses a Restart setting. When it fails, the
// values read last stay in use; at start those are the environment's and the defaults, which may allow
// more than what the owner saved, so stop the start unless that does no harm.
func (s *Settings) Load(ctx context.Context) error {
	if err := s.lock(ctx); err != nil {
		return err
	}
	defer s.unlock()
	return s.load(ctx)
}

// runWait is how long one read of Run may take. It guards against a lost connection; it is no choice of a
// product's.
const runWait = 10 * time.Second

// Run calls Load every so often until ctx ends, so that a process learns what another one saved. A read
// that fails is logged and tried again next time.
func (s *Settings) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			// Section and Save wait while a read runs, so one that hangs must end.
			read, cancel := context.WithTimeout(ctx, runWait)
			err := s.Load(read)
			cancel()
			if err != nil && ctx.Err() == nil {
				s.c.Logger.Warn("settings: not read; the last values stay in use", "error", err)
			}
		}
	}
}

func (s *Settings) lock(ctx context.Context) error {
	select {
	case s.change <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Settings) unlock() { <-s.change }

// load is Load with the lock held.
func (s *Settings) load(ctx context.Context) error {
	rows, err := s.c.Store.Saved(ctx)
	if err != nil {
		s.started = true
		return fmt.Errorf("settings: read the saved values: %w", err)
	}
	saved := make(map[string]Saved, len(rows))
	for _, r := range rows {
		if s.byKey[r.Key] != nil { // a row of a setting that is gone stays, and does nothing
			saved[r.Key] = r
		}
	}
	s.apply(saved)
	return nil
}

// apply puts what is saved in use, and says what changed.
func (s *Settings) apply(saved map[string]Saved) {
	next, source := s.resolve(saved)
	in := maps.Clone(next)
	var changed []string
	for i := range s.list {
		k := s.list[i].Key
		if s.started && s.list[i].Effect == Restart {
			in[k] = s.in[k]
		}
		if in[k] != s.in[k] || !s.told && s.list[i].Kind != Secret {
			changed = append(changed, k)
		}
	}
	s.mu.Lock()
	s.saved, s.next, s.in, s.source = saved, next, in, source
	s.mu.Unlock()
	s.started, s.told = true, true
	s.note(saved)
	if len(changed) > 0 && s.c.OnChange != nil {
		s.c.OnChange(Values{s.byKey, in}, changed)
	}
}

// Source is where the value that counts comes from.
type Source string

const (
	FromSaved   Source = "saved"
	FromServer  Source = "server"
	FromDefault Source = "default"
)

// The reasons a saved value is not used.
const (
	ProblemServer  = "server_wins" // the environment sets it, and wins
	ProblemInvalid = "invalid"     // it can't be used (any more)
)

// resolve is the one place that knows which value counts.
func (s *Settings) resolve(saved map[string]Saved) (map[string]string, map[string]Source) {
	values, source := make(map[string]string, len(s.list)), make(map[string]Source, len(s.list))
	for i := range s.list {
		d := &s.list[i]
		if d.Kind == Secret {
			continue
		}
		env, inEnv := s.env[d.Key]
		mine, usable := "", false
		if row, ok := saved[d.Key]; ok && s.problem(d, row) == "" {
			mine, _ = d.parse(row.Value)
			usable = d.Order != ServerOnly
		}
		switch {
		case usable: // with ServerWins only when the environment doesn't set it (problem)
			values[d.Key], source[d.Key] = mine, FromSaved
		case inEnv:
			values[d.Key], source[d.Key] = env, FromServer
		default:
			values[d.Key], source[d.Key] = d.fallback(), FromDefault
		}
	}
	return values, source
}

// problem is why a saved value is not used, or "".
func (s *Settings) problem(d *Setting, row Saved) string {
	if _, inEnv := s.env[d.Key]; inEnv && d.Order == ServerWins {
		return ProblemServer
	}
	if _, code := d.parse(row.Value); code != "" {
		return ProblemInvalid
	}
	return ""
}

// note logs, once until it changes, what someone who runs the host would wonder about.
func (s *Settings) note(saved map[string]Saved) {
	for i := range s.list {
		d := &s.list[i]
		if d.Order == ServerOnly || d.Kind == Secret {
			continue
		}
		why := ""
		if row, ok := saved[d.Key]; ok {
			why = s.problem(d, row)
			if _, inEnv := s.env[d.Key]; inEnv && why == "" {
				why = "overrides"
			}
		}
		if s.noted[d.Key] == why {
			continue
		}
		s.noted[d.Key] = why
		switch why {
		case "overrides":
			s.c.Logger.Info("settings: the value saved on the page is used, not the variable", "setting", d.Key, "variable", d.Env)
		case ProblemServer:
			s.c.Logger.Info("settings: the variable is used, not the value saved on the page", "setting", d.Key, "variable", d.Env)
		case ProblemInvalid:
			s.c.Logger.Warn("settings: a saved value can't be used", "setting", d.Key)
		}
	}
}

// View is one setting as the page shows it.
type View struct {
	Key     string `json:"key"`
	Section string `json:"section"`
	Kind    Kind   `json:"kind"`
	Order   Order  `json:"order,omitempty"`
	// Editable: the page may change it now.
	Editable bool `json:"editable"`
	// Value is the one that counts, and Source where it comes from. Both are empty for a Secret.
	Value  string `json:"value"`
	Source Source `json:"source,omitempty"`
	// InUse is there while something still uses another value: until a restart, or until another program
	// asks (the product fills that one in).
	InUse  *string `json:"inUse,omitempty"`
	Effect Effect  `json:"effect,omitempty"`
	// Env is the variable's name, and Server its value when it is set.
	Env    string  `json:"env,omitempty"`
	Server *string `json:"server,omitempty"`
	// Default is the value when nothing sets it.
	Default string `json:"default"`
	// Saved is the row's text, also when it is not used; Problem then says why. The page sends it back.
	Saved   *string    `json:"saved,omitempty"`
	SavedAt *time.Time `json:"savedAt,omitempty"`
	Problem string     `json:"problem,omitempty"`
	// What the form checks before it sends.
	Min      string   `json:"min,omitempty"`
	Max      string   `json:"max,omitempty"`
	Zero     bool     `json:"zero,omitempty"`
	Optional bool     `json:"optional,omitempty"`
	Choices  []string `json:"choices,omitempty"`
	// Set says of a Secret whether it is there.
	Set bool `json:"set,omitempty"`
}

// Section reads the saved values and answers the settings of a section in the list's order, or all of them
// for "". Only for whoever may open the page.
func (s *Settings) Section(ctx context.Context, section string) ([]View, error) {
	if err := s.lock(ctx); err != nil {
		return nil, err
	}
	defer s.unlock()
	if err := s.load(ctx); err != nil {
		return nil, err
	}
	return s.views(section), nil
}

func (s *Settings) views(section string) []View {
	views := []View{}
	for i := range s.list {
		d := &s.list[i]
		if section != "" && d.Section != section {
			continue
		}
		v := View{Key: d.Key, Section: d.Section, Kind: d.Kind, Order: d.Order, Env: d.Env, Effect: d.Effect}
		if d.Kind == Secret {
			v.Set = s.isSet[d.Key]
			views = append(views, v)
			continue
		}
		v.Value, v.Source, v.Default = s.next[d.Key], s.source[d.Key], d.fallback()
		v.Editable = !s.locked(d)
		v.Zero, v.Optional, v.Choices = d.Zero, d.Optional, d.Choices
		v.Min, v.Max = d.bounds()
		if in := s.in[d.Key]; in != v.Value {
			v.InUse = &in
		}
		if env, ok := s.env[d.Key]; ok {
			v.Server = &env
		}
		if row, ok := s.saved[d.Key]; ok && d.Order != ServerOnly {
			v.Saved, v.SavedAt, v.Problem = &row.Value, &row.At, s.problem(d, row)
		}
		views = append(views, v)
	}
	return views
}

func (s *Settings) locked(d *Setting) bool {
	_, inEnv := s.env[d.Key]
	return d.Kind == Secret || d.Order == ServerOnly || d.Order == ServerWins && inEnv
}

// Change is one change that the page asks for.
type Change struct {
	Key string `json:"key"`
	// Value is the new value; null removes the saved one, so that the next in the Order counts.
	Value *string `json:"value"`
	// Was is View.Saved as the page got it, null for none.
	Was *string `json:"was"`
}

// Save checks the changes to one section and saves all of them or none. by is who does it, for the
// product's table and audit row; the product has checked that they may. The values are in use when it
// returns. It answers the section as Section does.
//
// Someone else's save of the same setting since the page was read is ErrChanged, and a value that can't be
// used is a *Refused with every field that is wrong.
func (s *Settings) Save(ctx context.Context, section, by string, changes []Change) ([]View, error) {
	if err := s.lock(ctx); err != nil {
		return nil, err
	}
	defer s.unlock()
	if err := s.load(ctx); err != nil {
		return nil, err
	}
	after := maps.Clone(s.saved)
	at := s.c.Now().UTC()
	var refused Refused
	var writes []Write
	seen := map[string]bool{}
	for _, c := range changes {
		d := s.byKey[c.Key]
		if d == nil || d.Section != section || seen[c.Key] {
			refused.Fields = append(refused.Fields, Field{c.Key, FieldUnknown})
			continue
		}
		seen[c.Key] = true
		row, exists := s.saved[c.Key]
		// A value that the environment keeps out of use may still be removed.
		if s.locked(d) && (c.Value != nil || d.Order == ServerOnly || d.Kind == Secret) {
			refused.Fields = append(refused.Fields, Field{c.Key, FieldLocked})
			continue
		}
		if exists != (c.Was != nil) || exists && *c.Was != row.Value {
			return nil, ErrChanged
		}
		w := Write{Key: c.Key, Old: c.Was}
		if c.Value != nil {
			text, code := d.parse(*c.Value)
			if code != "" {
				refused.Fields = append(refused.Fields, Field{c.Key, code})
				continue
			}
			if exists && text == row.Value {
				continue
			}
			w.New = &text
			after[c.Key] = Saved{c.Key, text, at}
		} else if exists {
			delete(after, c.Key)
		} else {
			continue
		}
		writes = append(writes, w)
	}
	if len(refused.Fields) > 0 {
		return nil, &refused
	}
	if len(writes) == 0 {
		return s.views(section), nil
	}
	if s.c.Check != nil {
		values, _ := s.resolve(after)
		if err := s.c.Check(Values{s.byKey, values}); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(writes, func(a, b Write) int { return strings.Compare(a.Key, b.Key) })
	if err := s.c.Store.Save(ctx, by, at, writes); err != nil {
		if errors.Is(err, ErrChanged) {
			return nil, ErrChanged
		}
		return nil, fmt.Errorf("settings: save: %w", err)
	}
	s.apply(after)
	return s.views(section), nil
}
