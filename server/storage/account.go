package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"
)

const (
	// After a failed sign-in, how long the next one waits. Calls in between get the same error.
	waitRefused  = 30 * time.Second
	waitNoAnswer = 5 * time.Second

	// While the old token is good, a call waits this long for a renewal, counted from its start.
	renewalWait = 2 * time.Second

	maxTokenLife = 24 * time.Hour
)

var (
	// ErrSignIn means that Supabase Auth refused the account: a wrong email or password, or a
	// project that does not allow this sign-in. Error.Code says which, such as invalid_credentials.
	ErrSignIn = errors.New("storage: Supabase Auth refused the sign-in")
	// ErrRole means that the account signed in, but its token is not for Config.Role. It is not used.
	ErrRole = errors.New("storage: the account's token is not for Role")
)

// account signs in with a password and keeps the token, for all calls of one Bucket.
type account struct {
	client               *http.Client
	url                  string
	key, email, password string
	role                 string

	mu         sync.Mutex
	token      string
	renew, end time.Time // of token
	retry      time.Time // no sign-in before it, after one that failed
	err        error     // of that one
	running    *signIn
}

// signIn is one sign-in that every call waiting for it shares. token and err are set before done
// closes.
type signIn struct {
	began time.Time
	done  chan struct{}
	token string
	err   error
}

// current is a token that has not ended. It signs in when there is none, or when the one it has ends
// soon; that one stays in use while a renewal fails or takes long.
func (a *account) current(ctx context.Context) (string, error) {
	a.mu.Lock()
	now := wallClock()
	old, end := a.token, a.end
	live := now.Before(end)
	if live && (now.Before(a.renew) || now.Before(a.retry)) {
		a.mu.Unlock()
		return old, nil
	}
	if now.Before(a.retry) {
		defer a.mu.Unlock()
		return "", a.err
	}
	if a.running == nil {
		a.running = &signIn{began: now, done: make(chan struct{})}
		// Others wait for it too, so it outlives the call that began it.
		go a.run(context.WithoutCancel(ctx), a.running)
	}
	s := a.running
	a.mu.Unlock()

	if live {
		// Not at once: a function that is suspended between requests might never finish the renewal.
		select {
		case <-s.done:
			if s.err == nil {
				return s.token, nil
			}
		case <-time.After(s.began.Add(renewalWait).Sub(now)):
		case <-ctx.Done():
			return "", noAnswer("sign in", ctx)
		}
		if wallClock().Before(end) {
			return old, nil
		}
	}
	select {
	case <-s.done:
		return s.token, s.err
	case <-ctx.Done():
		return "", noAnswer("sign in", ctx)
	}
}

func (a *account) run(ctx context.Context, s *signIn) {
	start := wallClock()
	token, life, err := a.send(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	s.token, s.err = token, err
	if err == nil {
		a.token, a.renew, a.end = token, start.Add(life-life/10), start.Add(life)
		a.retry, a.err = time.Time{}, nil
	} else {
		wait := waitRefused
		if e := (*Error)(nil); errors.As(err, &e) && (e.Status == 0 || e.Status >= 500) {
			wait = waitNoAnswer
		}
		a.retry, a.err = wallClock().Add(wait), err
	}
	a.running = nil
	close(s.done)
}

func (a *account) send(ctx context.Context) (token string, life time.Duration, err error) {
	ctx, cancel := context.WithTimeout(ctx, metaTimeout)
	defer cancel()
	body, err := json.Marshal(map[string]string{"email": a.email, "password": a.password})
	if err != nil {
		return "", 0, errors.New("storage: could not make the request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.url, bytes.NewReader(body))
	if err != nil {
		return "", 0, errors.New("storage: could not make the request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", a.key)
	res, err := a.client.Do(req)
	if err != nil {
		return "", 0, noAnswer("sign in", ctx)
	}
	defer drain(res)
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return "", 0, noAnswer("sign in", ctx)
	}
	if res.StatusCode/100 != 2 {
		return "", 0, signInRefused(res.StatusCode, raw)
	}
	var answer struct {
		Token string `json:"access_token"`
		Life  int64  `json:"expires_in"` // seconds
	}
	if json.Unmarshal(raw, &answer) != nil || answer.Token == "" || answer.Life <= 0 || notVisible.MatchString(answer.Token) {
		return "", 0, errors.New("storage: sign in: unreadable answer")
	}
	if tokenRole(answer.Token) != a.role {
		return "", 0, ErrRole
	}
	return answer.Token, time.Duration(min(answer.Life, int64(maxTokenLife/time.Second))) * time.Second, nil
}

var authCode = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// signInRefused reads an answer such as {"code":400,"error_code":"invalid_credentials","msg":"…"}.
func signInRefused(status int, raw []byte) error {
	e := &Error{Op: "sign in", Status: status}
	var body struct {
		Code string `json:"error_code"`
	}
	if json.Unmarshal(raw, &body) == nil && authCode.MatchString(body.Code) {
		e.Code = body.Code
	}
	// Too many requests says nothing about the account.
	if status/100 == 4 && status != http.StatusTooManyRequests {
		e.cause = ErrSignIn
	}
	return e
}

// wallClock is the time without Go's monotonic reading, which can stand still while a machine or a
// serverless function is suspended: an ended token would then look good.
func wallClock() time.Time { return time.Now().Round(0) }
