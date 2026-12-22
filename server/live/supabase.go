package live

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// supabaseEvent is the Broadcast event name; the web transport listens for the same one.
const supabaseEvent = "change"

const defaultSupabaseTimeout = 2 * time.Second

// SupabaseConfig is a Supabase project's address and its publishable key.
type SupabaseConfig struct {
	// URL is the project's address, https://<ref>.supabase.co, without a path. http only on
	// loopback.
	URL string
	// Key is the publishable key (sb_publishable_…, or the older anon key). A secret key is
	// refused: nothing here needs one, and the page uses the same key.
	Key string
	// Timeout of one push, which the request waits for; default 2 s.
	Timeout time.Duration
}

// Supabase is a Publisher that sends each signal through Supabase Realtime Broadcast, on a public
// channel. Anyone with the publishable key can join a public channel whose name they know, so take
// topics from Topics. It is safe for concurrent use.
type Supabase struct {
	endpoint string
	key      string
	client   *http.Client
}

// NewSupabase checks c, so a mistake stops the server at start.
func NewSupabase(c SupabaseConfig) (*Supabase, error) {
	u, err := url.Parse(c.URL)
	if err != nil || u.Host == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))) {
		return nil, errors.New("live: URL must be the project's https address without a path")
	}
	if c.Key == "" {
		return nil, errors.New("live: Key is required")
	}
	if secretKey(c.Key) {
		return nil, errors.New("live: Key must be the publishable key, not a secret one")
	}
	if c.Timeout <= 0 {
		c.Timeout = defaultSupabaseTimeout
	}
	return &Supabase{
		endpoint: u.Scheme + "://" + u.Host + "/realtime/v1/api/broadcast",
		key:      c.Key,
		client: &http.Client{
			Timeout:       c.Timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

type broadcast struct {
	Messages []broadcastMessage `json:"messages"`
}

type broadcastMessage struct {
	Topic   string            `json:"topic"`
	Event   string            `json:"event"`
	Payload map[string]string `json:"payload"`
	Private bool              `json:"private"`
}

// Publish implements Publisher. It waits for Supabase's answer, because a function may be frozen
// once its response is sent, but not for ctx to be cancelled: the write is stored, so the other
// pages are told also when the person who made it has gone. The error names no topic, key or
// address.
func (s *Supabase) Publish(ctx context.Context, topic, stamp string) error {
	if err := check(topic, stamp); err != nil {
		return err
	}
	body, err := json.Marshal(broadcast{Messages: []broadcastMessage{{
		Topic: topic, Event: supabaseEvent, Payload: map[string]string{"stamp": stamp},
	}}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("live: Supabase Realtime request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", s.key)
	res, err := s.client.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return errors.New("live: Supabase Realtime did not answer in time")
		}
		return errors.New("live: Supabase Realtime could not be reached")
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)) // so the connection is reused
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("live: Supabase Realtime answered %d", res.StatusCode)
	}
	return nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// secretKey says whether key is one that passes row-level security: a secret key, or a JWT whose
// role is anything but anon. The signature does not matter: this catches a pasted mistake.
func secretKey(key string) bool {
	if strings.HasPrefix(key, "sb_") {
		return !strings.HasPrefix(key, "sb_publishable_")
	}
	parts := strings.Split(key, ".")
	if len(parts) != 3 {
		return false
	}
	var claims struct {
		Role string `json:"role"`
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	return err != nil || json.Unmarshal(raw, &claims) != nil || claims.Role != "anon"
}
