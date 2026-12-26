package google

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/speech"
	"github.com/more-than-code/product-kit/server/speech/speechtest"
	"github.com/more-than-code/product-kit/server/usage/price"
)

func client(t *testing.T, key, base string) *Client {
	t.Helper()
	c, err := New(Config{Key: key, BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSpeak(t *testing.T) {
	fake := speechtest.New(t)
	c := client(t, speechtest.Key, fake.URL)
	res, err := c.Speak(t.Context(), speech.Request{Text: "你好， 世界", Language: "zh", Voice: "cmn-CN-Chirp3-HD-Aoede"})
	if err != nil || res.Length != 1008*time.Millisecond || len(res.MP3) != 42*96 || res.Model != "chirp3-hd" ||
		res.Counts != (price.Counts{Chars: 6}) {
		t.Errorf("%v %v, %d bytes, %s %+v", err, res.Length, len(res.MP3), res.Model, res.Counts)
	}
	want := speechtest.Heard{Service: "Google", Text: "你好， 世界", Voice: "cmn-CN-Chirp3-HD-Aoede", Language: "cmn-CN"}
	if h := fake.Heard(); len(h) != 1 || h[0] != want {
		t.Errorf("%+v", h)
	}
	if _, err := c.Speak(t.Context(), speech.Request{Text: strings.Repeat("a", MaxText), Voice: "en-US-Chirp3-HD-Aoede"}); err != nil {
		t.Error("the longest text:", err)
	}
}

// TestRequest holds the request to Google's definition of the API.
func TestRequest(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.RequestURI + " " + r.Header.Get("X-Goog-Api-Key") + " " + r.Header.Get("Content-Type") + " " + string(b)
		w.Write([]byte("{}"))
	}))
	defer srv.Close()
	res, err := client(t, "k", srv.URL).Speak(t.Context(), speech.Request{Text: "Hi", Voice: "en-US-Chirp3-HD-Charon"})
	if want := `POST /v1/text:synthesize k application/json {"audioConfig":{"audioEncoding":"MP3"},"input":{"text":"Hi"},"voice":{"languageCode":"en-US","name":"en-US-Chirp3-HD-Charon"}}`; got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	// An answer without audio was charged all the same.
	if !errors.Is(err, speech.ErrAudio) || res.Counts.Chars != 2 {
		t.Errorf("no audio: %v %+v", err, res)
	}
}

func TestRefusedBeforeSending(t *testing.T) {
	fake := speechtest.New(t)
	c := client(t, speechtest.Key, fake.URL)
	const voice = "en-US-Chirp3-HD-Aoede"
	for _, x := range []struct {
		name string
		r    speech.Request
		want error
	}{
		{"blank", speech.Request{Text: " ", Voice: voice}, speech.ErrText},
		{"too long in bytes", speech.Request{Text: strings.Repeat("語", 1667), Voice: voice}, speech.ErrText},
		{"no voice", speech.Request{Text: "Hi"}, speech.ErrVoice},
		{"a voice with another price", speech.Request{Text: "Hi", Voice: "en-US-Studio-O"}, speech.ErrVoice},
		{"half a name", speech.Request{Text: "Hi", Voice: "en-US-Chirp3-HD-"}, speech.ErrVoice},
		{"another language", speech.Request{Text: "Hi", Language: "ja", Voice: voice}, speech.ErrVoice},
	} {
		if res, err := c.Speak(t.Context(), x.r); !errors.Is(err, x.want) || res.Counts != (price.Counts{}) {
			t.Errorf("%s: %v %+v", x.name, err, res.Counts)
		}
	}
	if h := fake.Heard(); len(h) != 0 {
		t.Errorf("sent %+v", h)
	}
}

func TestRefused(t *testing.T) {
	fake := speechtest.New(t)
	r := speech.Request{Text: "Hi", Voice: "en-US-Chirp3-HD-Aoede"}
	bad := client(t, "wrong-key", fake.URL)
	_, err := bad.Speak(t.Context(), r)
	var refusal *speech.Refusal
	if !errors.Is(err, speech.ErrKey) || !errors.As(err, &refusal) || refusal.Status != 400 || refusal.Code != "API_KEY_INVALID" {
		t.Error("a refused key:", err)
	}
	if _, err := bad.Voices(t.Context()); !errors.Is(err, speech.ErrKey) || strings.Contains(err.Error(), "wrong-key") {
		t.Error("a refused key for the voices:", err)
	}
	fake.Fail(http.StatusServiceUnavailable, 1)
	res, err := client(t, speechtest.Key, fake.URL).Speak(t.Context(), r)
	if !errors.Is(err, speech.ErrRefused) || errors.Is(err, speech.ErrKey) || res.Counts != (price.Counts{}) {
		t.Errorf("down: %v %+v", err, res.Counts)
	}
}

// TestVoiceLanguages: the languages are Google's, and the name's when Google gives none.
func TestVoiceLanguages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"voices":[{"name":"en-US-Chirp3-HD-A","languageCodes":["en-US","es-US"]},{"name":"en-US-Chirp3-HD-B"}]}`))
	}))
	defer srv.Close()
	list, err := client(t, "k", srv.URL).Voices(t.Context())
	if err != nil || len(list) != 2 || !list[0].Speaks("es") || !list[1].Speaks("en") || list[1].Speaks("es") {
		t.Errorf("%+v %v", list, err)
	}
}

func TestVoices(t *testing.T) {
	list, err := client(t, speechtest.Key, speechtest.New(t).URL).Voices(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(list)
	if want := `[{"ID":"cmn-CN-Chirp3-HD-Aoede","Languages":["cmn-CN"]},{"ID":"en-US-Chirp3-HD-Aoede","Languages":["en-US"]},` +
		`{"ID":"en-US-Chirp3-HD-Charon","Languages":["en-US"]},{"ID":"fr-FR-Chirp3-HD-Aoede","Languages":["fr-FR"]},` +
		`{"ID":"ja-JP-Chirp3-HD-Aoede","Languages":["ja-JP"]}]`; string(got) != want {
		t.Errorf("%s", got)
	}
}
