package speechtest_test

import (
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/speech"
	"github.com/more-than-code/product-kit/server/speech/google"
	"github.com/more-than-code/product-kit/server/speech/openai"
	"github.com/more-than-code/product-kit/server/speech/speechtest"
)

func TestSilence(t *testing.T) {
	for d, want := range map[time.Duration]time.Duration{
		time.Second: 1008 * time.Millisecond, 1200 * time.Millisecond: 1200 * time.Millisecond, 1: 24 * time.Millisecond,
	} {
		if got, err := speech.Length(speechtest.Silence(d)); err != nil || got != want {
			t.Errorf("%v: %v %v", d, got, err)
		}
	}
}

// TestBothConnections: a zero Fake serves both, and Misread and Fail count down.
func TestBothConnections(t *testing.T) {
	var fake speechtest.Fake
	srv := httptest.NewServer(&fake)
	defer srv.Close()
	oai, err := openai.New(openai.Config{Key: speechtest.Key, BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	goo, err := google.New(google.Config{Key: speechtest.Key, BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	const text = "A sentence of forty characters, or about."
	for _, s := range []struct {
		speech.Speaker
		voice string
	}{{oai, "marin"}, {goo, "en-US-Chirp3-HD-Charon"}} {
		r := speech.Request{Text: text, Language: "en", Voice: s.voice}
		if res, err := s.Speak(t.Context(), r); err != nil || res.Length < speechtest.Length(text) {
			t.Errorf("%s: %v %v", s.voice, res.Length, err)
		}
		fake.Fail(500, 1)
		if _, err := s.Speak(t.Context(), r); !errors.Is(err, speech.ErrRefused) {
			t.Errorf("%s, failing: %v", s.voice, err)
		}
		if _, err := s.Speak(t.Context(), r); err != nil {
			t.Errorf("%s, up again: %v", s.voice, err)
		}
	}
	r := speech.Request{Text: text, Voice: "marin"}
	fake.Misread(1)
	if res, err := oai.Speak(t.Context(), r); err != nil || res.Counts.Input != 400 {
		t.Errorf("misread once: %v %+v", err, res.Counts)
	}
	fake.Misread(2)
	if _, err := oai.Speak(t.Context(), r); !errors.Is(err, speech.ErrMisread) {
		t.Error("misread twice:", err)
	}
	if n := len(fake.Heard()); n != 3+3+2+2 {
		t.Errorf("heard %d", n)
	}
}
