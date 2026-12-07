package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// ResendEndpoint is Resend's send-email URL.
const ResendEndpoint = "https://api.resend.com/emails"

// DefaultTimeout bounds one send when Config.Timeout is zero.
const DefaultTimeout = 10 * time.Second

// Config is a Resend sender's configuration. APIKey and From are required;
// the product reads them from its own settings (Briefed and Tutored use
// RESEND_API_KEY, EMAIL_FROM and EMAIL_REPLY_TO).
type Config struct {
	APIKey string
	// From is the sender, such as "Tutored <no-reply@example.com>".
	From string
	// ReplyTo, when set, is where replies to the no-reply sender go.
	ReplyTo string
	// Timeout bounds one send; zero means DefaultTimeout.
	Timeout time.Duration
	// Client is the HTTP client; nil means a new one. Endpoint, when set,
	// replaces ResendEndpoint. Both are for tests.
	Client   *http.Client
	Endpoint string
}

// Resend sends through Resend's HTTP API, with no SDK.
type Resend struct {
	key      string
	from     string
	replyTo  string
	timeout  time.Duration
	client   *http.Client
	endpoint string
}

var _ Sender = (*Resend)(nil)

// NewResend returns a Resend sender, or ErrNotConfigured when the key or
// the sender address is blank.
func NewResend(c Config) (*Resend, error) {
	key, from := strings.TrimSpace(c.APIKey), strings.TrimSpace(c.From)
	if key == "" || from == "" {
		return nil, ErrNotConfigured
	}
	r := &Resend{
		key:      key,
		from:     from,
		replyTo:  strings.TrimSpace(c.ReplyTo),
		timeout:  c.Timeout,
		client:   c.Client,
		endpoint: c.Endpoint,
	}
	if r.timeout <= 0 {
		r.timeout = DefaultTimeout
	}
	if r.client == nil {
		r.client = &http.Client{}
	}
	if r.endpoint == "" {
		r.endpoint = ResendEndpoint
	}
	return r, nil
}

type resendBody struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	ReplyTo string   `json:"reply_to,omitempty"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html,omitempty"`
}

// Send posts one message. It returns ErrInvalid for a bad message,
// *StatusError when Resend refuses it, or the transport's error (which
// names the endpoint, never the message).
func (r *Resend) Send(ctx context.Context, m Message) error {
	if err := m.Valid(); err != nil {
		return err
	}
	body, err := json.Marshal(resendBody{
		From:    r.from,
		To:      []string{strings.TrimSpace(m.To)},
		ReplyTo: r.replyTo,
		Subject: m.Subject,
		Text:    m.Text,
		HTML:    m.HTML,
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	// The answer's body is not read into errors: a refusal can echo the address.
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return &StatusError{Status: res.StatusCode}
	}
	return nil
}
