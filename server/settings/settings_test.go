package settings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/more-than-code/product-kit/server/settings"
	"github.com/more-than-code/product-kit/server/settings/settingstest"
)

func list() []settings.Setting {
	return []settings.Setting{
		{Key: "chat.day", Section: "chats", Kind: settings.USD, Env: "CHAT_DAY_USD", Default: "2", Min: 60_000, Max: 50_000_000, Zero: true},
		{Key: "chat.one", Section: "chats", Kind: settings.USD, Optional: true, Min: 60_000},
		{Key: "chat.messages", Section: "chats", Kind: settings.Count, Env: "CHAT_MESSAGES", Default: "40", Optional: true, Min: 1},
		{Key: "chat.free", Section: "chats", Kind: settings.Count, Env: "CHAT_FREE", Default: "5"},
		{Key: "chat.keep", Section: "chats", Kind: settings.Switch, Env: "CHAT_KEEP", Order: settings.ServerWins},
		{Key: "chat.model", Section: "chats", Kind: settings.Text, Env: "CHAT_MODEL", Order: settings.ServerOnly},
		{Key: "chat.key", Section: "chats", Kind: settings.Secret, Env: "CHAT_KEY", Order: settings.ServerOnly},
		{Key: "mail.quiet", Section: "mail", Kind: settings.Duration, Default: "10m", Min: 60, Max: 86400, Effect: settings.Restart},
		{Key: "mail.who", Section: "mail", Kind: settings.Choice, Default: "owner", Choices: []string{"nobody", "owner", "everyone"}},
	}
}

type changes = []settings.Change

func text(s string) *string { return &s }

func build(t *testing.T, env map[string]string, edit func(*settings.Config)) (*settings.Settings, *settingstest.Mem) {
	t.Helper()
	mem := &settingstest.Mem{}
	c := settings.Config{Settings: list(), Store: mem, Getenv: func(k string) string { return env[k] }, Logger: slog.New(slog.DiscardHandler)}
	if edit != nil {
		edit(&c)
	}
	s, err := settings.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return s, mem
}

func view(t *testing.T, s *settings.Settings, key string) settings.View {
	t.Helper()
	all, err := s.Section(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range all {
		if v.Key == key {
			return v
		}
	}
	t.Fatalf("no %s", key)
	return settings.View{}
}

func put(t *testing.T, mem *settingstest.Mem, key, value string) {
	t.Helper()
	w := settings.Write{Key: key, New: &value}
	rows, _ := mem.Saved(t.Context())
	for _, r := range rows {
		if r.Key == key {
			w.Old = &r.Value
		}
	}
	if err := mem.Save(t.Context(), "", time.Now(), []settings.Write{w}); err != nil {
		t.Fatal(err)
	}
}

// TestOrder is the rule itself: every order, with every combination of places.
func TestOrder(t *testing.T) {
	for _, c := range []struct {
		order         settings.Order
		env, saved    string
		want          string
		source        settings.Source
		problem       string
		editable      bool
		savedIsListed bool
	}{
		{settings.SavedWins, "", "", "1", settings.FromDefault, "", true, false},
		{settings.SavedWins, "2", "", "2", settings.FromServer, "", true, false},
		{settings.SavedWins, "", "3", "3", settings.FromSaved, "", true, true},
		{settings.SavedWins, "2", "3", "3", settings.FromSaved, "", true, true},
		{settings.SavedWins, "2", "junk", "2", settings.FromServer, settings.ProblemInvalid, true, true},
		{settings.SavedWins, "", "999", "1", settings.FromDefault, settings.ProblemInvalid, true, true},
		{settings.ServerWins, "", "", "1", settings.FromDefault, "", true, false},
		{settings.ServerWins, "2", "", "2", settings.FromServer, "", false, false},
		{settings.ServerWins, "", "3", "3", settings.FromSaved, "", true, true},
		{settings.ServerWins, "2", "3", "2", settings.FromServer, settings.ProblemServer, false, true},
		{settings.ServerOnly, "", "", "1", settings.FromDefault, "", false, false},
		{settings.ServerOnly, "2", "3", "2", settings.FromServer, "", false, false},
		{settings.ServerOnly, "", "3", "1", settings.FromDefault, "", false, false},
	} {
		s, mem := build(t, map[string]string{"N": c.env}, func(cfg *settings.Config) {
			cfg.Settings = []settings.Setting{{Key: "n", Section: "x", Kind: settings.Count, Env: "N", Default: "1", Max: 100, Order: c.order}}
		})
		if c.saved != "" {
			put(t, mem, "n", c.saved)
		}
		v := view(t, s, "n")
		if v.Value != c.want || v.Source != c.source || v.Problem != c.problem || v.Editable != c.editable || (v.Saved != nil) != c.savedIsListed {
			t.Errorf("%q, variable %q, saved %q: %+v", c.order, c.env, c.saved, v)
		}
		if n, ok := s.Values().Count("n"); !ok || c.want != string(rune('0'+n)) {
			t.Errorf("%q, variable %q, saved %q: Count %d, %v, want %s", c.order, c.env, c.saved, n, ok, c.want)
		}
	}
}

func TestValues(t *testing.T) {
	s, _ := build(t, map[string]string{"CHAT_DAY_USD": " $2.50 ", "CHAT_MODEL": "small-1", "CHAT_KEEP": "on", "CHAT_MESSAGES": "none"}, nil)
	v := s.Values()
	if n, ok := v.USD("chat.day"); n != 2_500_000 || !ok {
		t.Error("USD", n, ok)
	}
	if n, ok := v.USD("chat.one"); n != 0 || ok {
		t.Error("an Optional without a Default is no limit:", n, ok)
	}
	if n, ok := v.Count("chat.messages"); n != 0 || ok {
		t.Error("none in the variable is no limit:", n, ok)
	}
	if d, ok := v.Duration("mail.quiet"); d != 10*time.Minute || !ok {
		t.Error("Duration", d, ok)
	}
	if !v.On("chat.keep") || v.Choice("mail.who") != "owner" || v.Text("chat.model") != "small-1" {
		t.Error("On, Choice or Text")
	}
	for name, f := range map[string]func(){
		"unknown": func() { v.USD("nope") }, "another kind": func() { v.Count("chat.day") }, "a secret": func() { v.Text("chat.key") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			f()
		}()
	}
}

func TestNewRefuses(t *testing.T) {
	mem := &settingstest.Mem{}
	for name, c := range map[string]settings.Config{
		"no list":  {Store: mem},
		"no store": {Settings: list()},
	} {
		if _, err := settings.New(c); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	good := settings.Setting{Key: "n", Section: "x", Kind: settings.Count, Default: "1"}
	for name, edit := range map[string]func(*settings.Setting){
		"key":              func(d *settings.Setting) { d.Key = "Not A Key" },
		"section":          func(d *settings.Setting) { d.Section = "" },
		"kind":             func(d *settings.Setting) { d.Kind = "money" },
		"order":            func(d *settings.Setting) { d.Order = "mine" },
		"effect":           func(d *settings.Setting) { d.Effect = "soon" },
		"no default":       func(d *settings.Setting) { d.Default = "" },
		"0, no Zero":       func(d *settings.Setting) { d.Default = "0" },
		"bad default":      func(d *settings.Setting) { d.Default = "one" },
		"default over Max": func(d *settings.Setting) { d.Max, d.Default = 5, "6" },
		"Max under Min":    func(d *settings.Setting) { d.Min, d.Max = 5, 4 },
		"server only":      func(d *settings.Setting) { d.Order = settings.ServerOnly },
		"secret, saved": func(d *settings.Setting) {
			*d = settings.Setting{Key: "n", Section: "x", Kind: settings.Secret, Env: "N"}
		},
		"choice, no values": func(d *settings.Setting) { d.Kind = settings.Choice },
		"count, choices":    func(d *settings.Setting) { d.Choices = []string{"1"} },
		"switch, optional":  func(d *settings.Setting) { d.Kind, d.Default, d.Optional = settings.Switch, "on", true },
	} {
		d := good
		edit(&d)
		if _, err := settings.New(settings.Config{Store: mem, Settings: []settings.Setting{d}, Getenv: func(string) string { return "" }}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	for name, two := range map[string][]settings.Setting{
		"a key twice":      {good, good},
		"a variable twice": {{Key: "a", Section: "x", Kind: settings.Switch, Env: "N"}, {Key: "b", Section: "x", Kind: settings.Switch, Env: "N"}},
	} {
		if _, err := settings.New(settings.Config{Store: mem, Settings: two, Getenv: func(string) string { return "" }}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestBadVariable: a wrong variable stops the start with its name and what it takes, never its value.
func TestBadVariable(t *testing.T) {
	for name, value := range map[string]string{
		"CHAT_DAY_USD": "hunter2", "CHAT_MESSAGES": "0", "CHAT_FREE": "0", "CHAT_KEEP": "yes", "CHAT_MODEL": "two\nlines",
	} {
		_, err := settings.New(settings.Config{Settings: list(), Store: &settingstest.Mem{}, Getenv: func(k string) string {
			if k == name {
				return value
			}
			return ""
		}})
		if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s=%q: %v", name, value, err)
		}
	}
	_, err := settings.New(settings.Config{Settings: list(), Store: &settingstest.Mem{}, Getenv: func(k string) string {
		if k == "CHAT_DAY_USD" {
			return "60"
		}
		return ""
	}})
	if err == nil || !strings.Contains(err.Error(), `at least 0.06 or 0, at most 50`) {
		t.Errorf("the error should say what fits: %v", err)
	}
}

func TestSaveRefuses(t *testing.T) {
	s, mem := build(t, map[string]string{"CHAT_KEEP": "off"}, nil)
	for _, c := range []struct{ key, value, code string }{
		{"chat.day", "0.05", settings.FieldTooSmall},
		{"chat.day", "50.01", settings.FieldTooLarge},
		{"chat.day", "5,00", settings.FieldInvalid},
		{"chat.day", "", settings.FieldInvalid},
		{"chat.day", "none", settings.FieldNoLimit},
		{"chat.one", "0", settings.FieldTooSmall},
		{"chat.free", "0", settings.FieldTooSmall}, // no Min and no Zero: 0 is still refused
		{"chat.messages", "1.5", settings.FieldInvalid},
		{"chat.messages", "-1", settings.FieldInvalid},
		{"chat.messages", "99999999999999999999", settings.FieldInvalid},
		{"chat.messages", "9999999999999999", settings.FieldTooLarge},
		{"chat.keep", "on", settings.FieldLocked},
		{"chat.model", "x", settings.FieldLocked},
		{"chat.key", "x", settings.FieldLocked},
		{"mail.who", "owner", settings.FieldUnknown}, // another section
		{"nope", "1", settings.FieldUnknown},
	} {
		_, err := s.Save(t.Context(), "chats", "me", changes{{Key: "chat.one", Value: text("1")}, {Key: c.key, Value: text(c.value)}}[btoi(c.key == "chat.one"):])
		var r *settings.Refused
		if !errors.As(err, &r) || !reflect.DeepEqual(r.Fields, []settings.Field{{Key: c.key, Code: c.code}}) {
			t.Errorf("%s=%q: %v, want %s", c.key, c.value, err, c.code)
		}
		if status, code, fields, ok := settings.Status(err); status != 400 || code != settings.CodeInvalid || fields["fields"] == nil || !ok {
			t.Errorf("Status: %d %s %v %v", status, code, fields, ok)
		}
	}
	for _, v := range []string{"5", "7d", "59s", "25h", "m", "1w"} {
		if _, err := s.Save(t.Context(), "mail", "me", changes{{Key: "mail.quiet", Value: text(v)}}); err == nil {
			t.Errorf("mail.quiet=%q was saved", v)
		}
	}
	if _, err := s.Save(t.Context(), "chats", "me", changes{{Key: "chat.one", Value: text("1")}, {Key: "chat.one", Value: text("2")}}); err == nil {
		t.Error("the same setting twice was saved")
	}
	if rows, _ := mem.Saved(t.Context()); len(rows) != 0 {
		t.Errorf("a refused save left %v", rows)
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestSaveAndClear(t *testing.T) {
	type heard struct {
		keys []string
		day  int64
	}
	var calls []heard
	s, mem := build(t, map[string]string{"CHAT_DAY_USD": "3"}, func(c *settings.Config) {
		c.OnChange = func(v settings.Values, keys []string) {
			day, _ := v.USD("chat.day")
			calls = append(calls, heard{keys, day})
		}
	})
	if err := s.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || len(calls[0].keys) != 8 || calls[0].day != 3_000_000 {
		t.Errorf("the first read must name every value but the secret, once: %v", calls)
	}
	calls = nil
	views, err := s.Save(t.Context(), "chats", "me", changes{
		{Key: "chat.messages", Value: text("none")}, {Key: "chat.day", Value: text("8.00")}, {Key: "chat.one", Value: nil},
	})
	if err != nil {
		t.Fatal(err)
	}
	if v := views[0]; len(views) != 7 || v.Value != "8" || v.Source != settings.FromSaved || *v.Server != "3" || *v.Saved != "8" || v.SavedAt == nil {
		t.Errorf("after a save: %+v", v)
	}
	if n, _ := s.Values().USD("chat.day"); n != 8_000_000 {
		t.Error("the saved value is not in use at once:", n)
	}
	if rows, _ := mem.Saved(t.Context()); len(rows) != 2 {
		t.Errorf("rows %v: removing nothing must write nothing", rows)
	}
	// "No limit" is a saved value like any other.
	if v := view(t, s, "chat.messages"); v.Value != settings.None || v.Source != settings.FromSaved {
		t.Errorf("%+v", v)
	}
	// The same as the variable is still saved: it stays when the variable changes.
	if _, err := s.Save(t.Context(), "chats", "me", changes{{Key: "chat.day", Value: text("3"), Was: text("8")}}); err != nil {
		t.Fatal(err)
	}
	if v := view(t, s, "chat.day"); v.Source != settings.FromSaved || v.Value != "3" {
		t.Errorf("%+v", v)
	}
	// Clear: the variable counts again. The value in use is the same, so nobody is told.
	if _, err := s.Save(t.Context(), "chats", "me", changes{{Key: "chat.day", Was: text("3")}}); err != nil {
		t.Fatal(err)
	}
	if v := view(t, s, "chat.day"); v.Source != settings.FromServer || v.Saved != nil {
		t.Errorf("%+v", v)
	}
	want := []heard{{[]string{"chat.day", "chat.messages"}, 8_000_000}, {[]string{"chat.day"}, 3_000_000}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("OnChange heard %v, want %v", calls, want)
	}
}

// TestChanged: a page that shows an old value saves nothing.
func TestChanged(t *testing.T) {
	s, mem := build(t, nil, nil)
	put(t, mem, "chat.day", "4")
	for _, was := range []*string{nil, text("5")} {
		_, err := s.Save(t.Context(), "chats", "me", changes{{Key: "chat.one", Value: text("1")}, {Key: "chat.day", Value: text("6"), Was: was}})
		if !errors.Is(err, settings.ErrChanged) {
			t.Errorf("%v, want ErrChanged", err)
		}
	}
	if status, code, _, ok := settings.Status(settings.ErrChanged); status != 409 || code != settings.CodeChanged || !ok {
		t.Error("Status", status, code, ok)
	}
	if _, _, _, ok := settings.Status(errors.New("other")); ok {
		t.Error("Status takes another error")
	}
	if rows, _ := mem.Saved(t.Context()); len(rows) != 1 {
		t.Errorf("rows %v", rows)
	}
}

func TestCheck(t *testing.T) {
	var saw int64
	s, mem := build(t, nil, func(c *settings.Config) {
		c.Check = func(v settings.Values) error {
			day, _ := v.USD("chat.day")
			one, limited := v.USD("chat.one")
			if saw = day; limited && one > day {
				return settings.Refuse("chat.one", "over_day")
			}
			return nil
		}
	})
	_, err := s.Save(t.Context(), "chats", "me", changes{{Key: "chat.day", Value: text("3")}, {Key: "chat.one", Value: text("4")}})
	var r *settings.Refused
	if !errors.As(err, &r) || r.Fields[0].Code != "over_day" || saw != 3_000_000 {
		t.Errorf("%v, saw %d", err, saw)
	}
	if rows, _ := mem.Saved(t.Context()); len(rows) != 0 {
		t.Errorf("rows %v", rows)
	}
	if n, _ := s.Values().USD("chat.day"); n != 2_000_000 {
		t.Error("a refused save is in use", n)
	}
}

// TestDatabaseDown: the last values stay, never "no limit" and never the larger default.
func TestDatabaseDown(t *testing.T) {
	s, mem := build(t, nil, nil)
	put(t, mem, "chat.day", "0.5")
	if err := s.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	down := errors.New("down")
	mem.Err = down
	if err := s.Load(t.Context()); !errors.Is(err, down) {
		t.Error(err)
	}
	if _, err := s.Section(t.Context(), "chats"); !errors.Is(err, down) {
		t.Error("a page must not show old values as today's:", err)
	}
	if _, err := s.Save(t.Context(), "chats", "me", changes{{Key: "chat.one", Value: text("1")}}); !errors.Is(err, down) {
		t.Error(err)
	}
	if n, _ := s.Values().USD("chat.day"); n != 500_000 {
		t.Error("in use:", n)
	}
}

func TestRestart(t *testing.T) {
	s, mem := build(t, nil, nil)
	put(t, mem, "mail.quiet", "20m")
	if err := s.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	quiet := func() time.Duration { d, _ := s.Values().Duration("mail.quiet"); return d }
	if quiet() != 20*time.Minute {
		t.Error("the first Load is the start:", quiet())
	}
	views, err := s.Save(t.Context(), "mail", "me", changes{{Key: "mail.quiet", Value: text("60m"), Was: text("20m")}})
	if err != nil {
		t.Fatal(err)
	}
	if v := views[0]; v.Value != "1h" || v.InUse == nil || *v.InUse != "20m" || quiet() != 20*time.Minute {
		t.Errorf("waiting for the restart: %+v, in use %v", v, quiet())
	}
	again, err := settings.New(settings.Config{Settings: list(), Store: mem, Getenv: func(string) string { return "" }})
	if err != nil || again.Load(t.Context()) != nil {
		t.Fatal(err)
	}
	if v := view(t, again, "mail.quiet"); v.InUse != nil || v.Value != "1h" {
		t.Errorf("after the restart: %+v", v)
	}
}

// TestSecretStaysHidden: neither the answer, an error nor the log has a secret, or a value in the log.
func TestSecretStaysHidden(t *testing.T) {
	var log bytes.Buffer
	env := map[string]string{"CHAT_KEY": "sk-marker", "CHAT_DAY_USD": "7.77", "CHAT_KEEP": "on"}
	s, mem := build(t, env, func(c *settings.Config) { c.Logger = slog.New(slog.NewTextHandler(&log, nil)) })
	put(t, mem, "chat.day", "8.88")
	put(t, mem, "chat.keep", "off")
	put(t, mem, "chat.one", "marker")
	put(t, mem, "chat.key", "sk-marker-2")
	for range 2 {
		views, err := s.Section(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(views)
		if strings.Contains(string(body), "sk-") {
			t.Fatalf("the answer has the secret: %s", body)
		}
	}
	if v := view(t, s, "chat.key"); !v.Set || v.Editable || v.Value != "" {
		t.Errorf("%+v", v)
	}
	out := log.String()
	for _, no := range []string{"sk-", "7.77", "8.88", "marker"} {
		if strings.Contains(out, no) {
			t.Errorf("the log has %q: %s", no, out)
		}
	}
	if strings.Count(out, "\n") != 3 || !strings.Contains(out, "CHAT_DAY_USD") || !strings.Contains(out, "CHAT_KEEP") {
		t.Errorf("want one line each for the override, the server's win and the wrong value:\n%s", out)
	}
}

// TestRemoveUnused: a saved value that the environment keeps out of use can still go.
func TestRemoveUnused(t *testing.T) {
	s, mem := build(t, map[string]string{"CHAT_KEEP": "on"}, nil)
	put(t, mem, "chat.keep", "off")
	if _, err := s.Save(t.Context(), "chats", "me", changes{{Key: "chat.keep", Was: text("off")}}); err != nil {
		t.Fatal(err)
	}
	if rows, _ := mem.Saved(t.Context()); len(rows) != 0 {
		t.Errorf("rows %v", rows)
	}
}

func TestRun(t *testing.T) {
	heard := make(chan struct{}, 1)
	s, mem := build(t, nil, func(c *settings.Config) { c.OnChange = func(settings.Values, []string) { heard <- struct{}{} } })
	if err := s.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	<-heard
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.Run(ctx, time.Millisecond); close(done) }()
	put(t, mem, "chat.day", "9") // as another process saves
	select {
	case <-heard:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not read the change")
	}
	stop()
	<-done
	if n, _ := s.Values().USD("chat.day"); n != 9_000_000 {
		t.Error(n)
	}
}

// hangs is a store whose reads end only with their context, as on a lost connection.
type hangs struct{ settingstest.Mem }

func (*hangs) Saved(ctx context.Context) ([]settings.Saved, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// TestRunHangs: a read of Run that hangs ends by itself, and lets the page's requests through.
func TestRunHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _ := build(t, nil, func(c *settings.Config) { c.Store = &hangs{} })
		ctx, stop := context.WithCancel(t.Context())
		go s.Run(ctx, time.Hour)
		time.Sleep(time.Hour + time.Second) // Run is reading now, and holds the lock
		start := time.Now()
		page, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		_, err := s.Section(page, "chats")
		// Its own read hangs too: an error of the read says that it got past the lock.
		if err == nil || !strings.Contains(err.Error(), "read the saved values") {
			t.Errorf("after %v: %v", time.Since(start), err)
		}
		stop()
		synctest.Wait()
	})
}

func TestAtOnce(t *testing.T) {
	s, _ := build(t, nil, nil)
	var wg sync.WaitGroup
	won := make(chan string, 8)
	for i := range 8 {
		wg.Go(func() {
			v := string(rune('1' + i))
			if _, err := s.Save(t.Context(), "chats", "me", changes{{Key: "chat.day", Value: &v}}); err == nil {
				won <- v
			} else if !errors.Is(err, settings.ErrChanged) {
				t.Error(err)
			}
			s.Values().USD("chat.day")
		})
	}
	wg.Wait()
	if len(won) != 1 {
		t.Fatalf("%d saves went through, want 1", len(won))
	}
	if v := view(t, s, "chat.day"); v.Value != <-won {
		t.Error(v.Value)
	}
}
