package live_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/live"
)

var (
	_ live.Publisher = (*live.Hub)(nil)
	_ live.Publisher = (*live.Supabase)(nil)
)

func jwt(role string) string {
	return "e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"role":"`+role+`"}`)) + ".sig"
}

// The request is the one Supabase's Broadcast guide shows and its server's BatchBroadcast reads.
func TestSupabaseRequest(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/realtime/v1/api/broadcast" || r.Header.Get("apikey") != "sb_publishable_x" ||
			r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "" {
			t.Errorf("%s %s %v", r.Method, r.URL.Path, r.Header)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	p, err := live.NewSupabase(live.SupabaseConfig{URL: srv.URL + "/", Key: "sb_publishable_x"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the person closed the page: the others are still told
	if err := p.Publish(ctx, "topic", "s1"); err != nil {
		t.Fatal(err)
	}
	m := got["messages"].([]any)[0].(map[string]any)
	if m["topic"] != "topic" || m["event"] != "change" || m["private"] != false || m["payload"].(map[string]any)["stamp"] != "s1" {
		t.Fatalf("message %v", m)
	}
}

func TestSupabaseFailuresNameNothing(t *testing.T) {
	hold := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Messages []struct{ Topic string } }
		_ = json.NewDecoder(r.Body).Decode(&b)
		switch b.Messages[0].Topic {
		case "slow-topic":
			<-hold
		case "moved-topic":
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
		default:
			http.Error(w, "key sb_publishable_x is wrong", http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	defer close(hold)
	p, _ := live.NewSupabase(live.SupabaseConfig{URL: srv.URL, Key: "sb_publishable_x", Timeout: 100 * time.Millisecond})
	gone, _ := live.NewSupabase(live.SupabaseConfig{URL: "http://127.0.0.1:1", Key: "sb_publishable_x"})
	for topic, c := range map[string]struct {
		p    *live.Supabase
		want string
	}{
		"slow-topic":    {p, "in time"},
		"moved-topic":   {p, "307"},
		"refused-topic": {p, "401"},
		"gone-topic":    {gone, "reached"},
	} {
		err := c.p.Publish(context.Background(), topic, "")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", topic, err)
			continue
		}
		for _, private := range []string{topic, "sb_", "127.0.0.1"} {
			if strings.Contains(err.Error(), private) {
				t.Errorf("the error tells %q: %v", private, err)
			}
		}
	}
	if err := p.Publish(context.Background(), "a b", ""); err != live.ErrTopic {
		t.Errorf("bad topic: %v", err)
	}
}

func TestNewSupabaseChecksItsConfig(t *testing.T) {
	const url = "https://ref.supabase.co"
	for _, key := range []string{"sb_publishable_x", jwt("anon")} {
		if _, err := live.NewSupabase(live.SupabaseConfig{URL: url, Key: key}); err != nil {
			t.Errorf("a publishable key was refused: %v", err)
		}
	}
	for _, c := range []live.SupabaseConfig{
		{URL: url}, {URL: url, Key: "sb_secret_x"}, {URL: url, Key: jwt("service_role")}, {URL: url, Key: "a.b.c"},
		{URL: "http://ref.supabase.co", Key: "sb_publishable_x"}, {URL: url + "/realtime/v1", Key: "sb_publishable_x"},
		{URL: "ref.supabase.co", Key: "sb_publishable_x"}, {Key: "sb_publishable_x"},
	} {
		if _, err := live.NewSupabase(c); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}
