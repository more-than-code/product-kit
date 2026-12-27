package anthropic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const hiddenKey = "sk-ant-very-hidden"

// checkClient has the SDK's own retries, which CheckKey must not use.
func checkClient(url string) sdk.Client {
	return sdk.NewClient(option.WithoutEnvironmentDefaults(), option.WithAPIKey(hiddenKey), option.WithBaseURL(url))
}

func apiError(kind string) string {
	return fmt.Sprintf(`{"type":"error","error":{"type":%q,"message":"very-hidden words"},"request_id":"req_1"}`, kind)
}

func TestCheckKey(t *testing.T) {
	entry := func(lifecycle string) string {
		return fmt.Sprintf(`{"type":"model","id":"claude-haiku-5-5","lifecycle":%q}`, lifecycle)
	}
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"works":              {200, entry("active"), nil},
		"a deprecated model": {200, entry("deprecated"), nil},
		"a retired model":    {200, entry("retired"), ErrModelUnavailable},
		// Anthropic's own answer to a made-up key, 2026-12-27.
		"a wrong key": {401, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"},"request_id":"req_011CiRi6x3DTfdwC7EeKhP4H"}`, ErrKeyRefused},
		"an organization on hold": {400, `{"type":"error","error":{"type":"invalid_request_error","message":"very-hidden words","details":{"error_code":"organization_on_hold"}}}`,
			ErrKeyRefused},
		"a spending limit":       {400, apiError("invalid_request_error"), ErrKeyRefused},
		"billing":                {402, apiError("billing_error"), ErrKeyRefused},
		"no permission":          {403, apiError("permission_error"), ErrKeyRefused},
		"no such model":          {404, apiError("not_found_error"), ErrModelUnavailable},
		"a time-out":             {408, apiError("timeout_error"), ErrUnavailable},
		"a conflict":             {409, apiError("conflict_error"), ErrUnavailable},
		"rate limit":             {429, apiError("rate_limit_error"), ErrUnavailable},
		"server error":           {500, apiError("api_error"), ErrUnavailable},
		"overloaded":             {529, apiError("overloaded_error"), ErrUnavailable},
		"a proxy's 403":          {403, `<html>very-hidden</html>`, ErrUnavailable},
		"a proxy's JSON":         {403, `{"error":{"type":"access_denied","message":"very-hidden"}}`, ErrUnavailable},
		"a proxy's 404":          {404, ``, ErrUnavailable},
		"a proxy's 200":          {200, `{"ok":true}`, ErrUnavailable},
		"a 200 that is not JSON": {200, `very-hidden`, ErrUnavailable},
		"a 200 of null":          {200, `null`, ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			asked := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked++
				body, _ := io.ReadAll(r.Body)
				if r.Method != http.MethodGet || r.URL.Path != "/v1/models/claude-haiku-5-5" || len(body) > 0 {
					t.Errorf("request = %s %s %q", r.Method, r.URL, body)
				}
				if !strings.Contains(r.Header.Get("Authorization"), hiddenKey) {
					t.Error("the key was not sent")
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			err := CheckKey(context.Background(), checkClient(srv.URL), "claude-haiku-5-5")
			if !errors.Is(err, tc.want) {
				t.Errorf("CheckKey = %v, want %v", err, tc.want)
			}
			if asked != 1 {
				t.Errorf("asked %d times, want 1", asked)
			}
			tellsNothing(t, err)
			if tc.status >= 400 && !strings.Contains(err.Error(), fmt.Sprint(tc.status)) {
				t.Errorf("%v lacks the status", err)
			}
		})
	}
}

// tellsNothing checks that an error, and whatever it wraps, has neither the key nor
// the provider's words.
func tellsNothing(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	if s := fmt.Sprintf("%v %+v", err, err); strings.Contains(s, "hidden") || strings.Contains(s, "x-api-key") {
		t.Errorf("the error tells too much: %s", s)
	}
	var answer *sdk.Error
	if errors.As(err, &answer) {
		t.Error("the error wraps the SDK's, which holds the request and its key")
	}
}

func TestCheckKeyNoAnswer(t *testing.T) {
	stop := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	defer slow.Close()
	defer close(stop)

	start := time.Now()
	err := CheckKey(context.Background(), checkClient(slow.URL), "claude-haiku-5-5")
	if took := time.Since(start); took < checkTimeout || took > 2*checkTimeout {
		t.Errorf("waited %v, want about %v", took, checkTimeout)
	}
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("too slow: %v", err)
	}
	tellsNothing(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := CheckKey(ctx, checkClient(slow.URL), "claude-haiku-5-5"); !errors.Is(err, ErrUnavailable) || !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled context: %v", err)
	}

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	err = CheckKey(context.Background(), checkClient(gone.URL), "claude-haiku-5-5")
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("no server: %v", err)
	}
	tellsNothing(t, err)

	broken := sdk.NewClient(option.WithoutEnvironmentDefaults(), option.WithAPIKey(hiddenKey+"\n"), option.WithBaseURL(slow.URL))
	err = CheckKey(context.Background(), broken, "claude-haiku-5-5")
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("a key with a line break: %v", err)
	}
	tellsNothing(t, err)
}

func TestCheckKeyNeedsAModel(t *testing.T) {
	err := CheckKey(context.Background(), checkClient("http://127.0.0.1:1"), "")
	if err == nil || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrKeyRefused) || errors.Is(err, ErrModelUnavailable) {
		t.Errorf("no model id: %v, want an error of its own", err)
	}
}
