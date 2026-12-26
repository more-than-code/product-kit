package azure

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

const jenny = "en-US-JennyNeural"

func client(t *testing.T, key, base string) *Client {
	t.Helper()
	c, err := New(Config{Key: key, BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// serve is a client of a service that gives one answer.
func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return client(t, "k", srv.URL)
}

func TestSpeak(t *testing.T) {
	fake := speechtest.New(t)
	c := client(t, speechtest.Key, fake.URL)
	const text = "Tom & \"Ann\": <break time=\"9s\"/>\n1 < 2"
	res, err := c.Speak(t.Context(), speech.Request{Text: text, Language: "en-GB", Voice: jenny})
	if err != nil || res.Length < 3*time.Second || len(res.MP3) == 0 || res.Model != "azure-neural" || res.Counts != (price.Counts{Chars: 37}) {
		t.Errorf("%v %v, %d bytes, %s %+v", err, res.Length, len(res.MP3), res.Model, res.Counts)
	}
	want := speechtest.Heard{Service: "Azure", Text: text, Voice: jenny, Language: "en-US"}
	if h := fake.Heard(); len(h) != 1 || h[0] != want {
		t.Errorf("%+v", h)
	}
	if _, err := c.Speak(t.Context(), speech.Request{Text: strings.Repeat("語", MaxText), Voice: "ja-JP-NanamiNeural"}); err != nil {
		t.Error("the longest text:", err)
	}
}

// TestBilled: a Chinese character counts twice, in every language that writes them.
func TestBilled(t *testing.T) {
	for text, want := range map[string]int64{"Hi, you.": 8, "你好， 世界": 10, "日本語です": 8, "한국어 韓國": 8, "かな": 2} {
		if n := billed(text); n != want {
			t.Errorf("%s: %d, want %d", text, n, want)
		}
	}
}

// TestRequest holds the request to Microsoft's REST reference.
func TestRequest(t *testing.T) {
	var got string
	c := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h := r.Header
		got = strings.Join([]string{r.Method, r.RequestURI, h.Get("Ocp-Apim-Subscription-Key"), h.Get("Content-Type"),
			h.Get("X-Microsoft-OutputFormat"), h.Get("User-Agent"), string(b)}, " ")
	})
	res, err := c.Speak(t.Context(), speech.Request{Text: "A&B", Voice: "zh-CN-liaoning-XiaobeiNeural"})
	if want := `POST /cognitiveservices/v1 k application/ssml+xml audio-24khz-96kbitrate-mono-mp3 product-kit ` +
		`<speak version="1.0" xmlns="http://www.w3.org/2001/10/synthesis" xml:lang="zh-CN-liaoning">` +
		`<voice name="zh-CN-liaoning-XiaobeiNeural">A&amp;B</voice></speak>`; got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	// Azure charges for a text its voice cannot read, and sends no audio.
	if !errors.Is(err, speech.ErrAudio) || res.Counts.Chars != 3 {
		t.Errorf("no audio: %v %+v", err, res)
	}
}

func TestCutAtTenMinutes(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Write(speechtest.Silence(10*time.Minute - time.Second))
	})
	res, err := c.Speak(t.Context(), speech.Request{Text: "Hi", Voice: jenny})
	if err == nil || res.MP3 != nil || res.Counts.Chars != 2 {
		t.Errorf("%v, %d bytes, %+v", err, len(res.MP3), res.Counts)
	}
}

func TestRefusedBeforeSending(t *testing.T) {
	fake := speechtest.New(t)
	c := client(t, speechtest.Key, fake.URL)
	for _, x := range []struct {
		name string
		r    speech.Request
		want error
	}{
		{"blank", speech.Request{Text: " \n", Voice: jenny}, speech.ErrText},
		{"too long", speech.Request{Text: strings.Repeat("a", MaxText+1), Voice: jenny}, speech.ErrText},
		{"no voice", speech.Request{Text: "Hi"}, speech.ErrVoice},
		{"an HD voice", speech.Request{Text: "Hi", Voice: "en-US-Ava:DragonHDLatestNeural"}, speech.ErrVoice},
		{"another HD voice", speech.Request{Text: "Hi", Voice: "en-US-AlloyMultilingualNeuralHD"}, speech.ErrVoice},
		{"OpenAI's voice", speech.Request{Text: "Hi", Voice: "en-US-AlloyTurboMultilingualNeural"}, speech.ErrVoice},
		{"its older kind", speech.Request{Text: "Hi", Voice: "en-US-NovaMultilingualNeural"}, speech.ErrVoice},
		{"a new one", speech.Request{Text: "Hi", Voice: "en-US-SageTurboMultilingualNeural"}, speech.ErrVoice},
		{"no language", speech.Request{Text: "Hi", Voice: "JennyNeural"}, speech.ErrVoice},
		{"markup", speech.Request{Text: "Hi", Voice: `en-US-A"><break/>Neural`}, speech.ErrVoice},
		{"markup before", speech.Request{Text: "Hi", Voice: "<break/>" + jenny}, speech.ErrVoice},
		{"markup after", speech.Request{Text: "Hi", Voice: jenny + "<break/>"}, speech.ErrVoice},
		{"another language", speech.Request{Text: "Hi", Language: "ja", Voice: jenny}, speech.ErrVoice},
	} {
		if res, err := c.Speak(t.Context(), x.r); !errors.Is(err, x.want) || res.Counts != (price.Counts{}) {
			t.Errorf("%s: %v %+v", x.name, err, res.Counts)
		}
	}
	if h := fake.Heard(); len(h) != 0 {
		t.Errorf("sent %+v", h)
	}
	if _, err := c.Speak(t.Context(), speech.Request{Text: "Bonjour", Language: "fr", Voice: "en-US-JennyMultilingualNeural"}); err != nil {
		t.Error("a multilingual voice:", err)
	}
}

func TestRefused(t *testing.T) {
	fake := speechtest.New(t)
	r := speech.Request{Text: "Hi", Voice: jenny}
	bad := client(t, "wrong-key", fake.URL)
	_, err := bad.Speak(t.Context(), r)
	var refusal *speech.Refusal
	if !errors.Is(err, speech.ErrKey) || !errors.As(err, &refusal) || refusal.Service != "Azure" || refusal.Status != 401 {
		t.Error("a refused key:", err)
	}
	if _, err := bad.Voices(t.Context()); !errors.Is(err, speech.ErrKey) || strings.Contains(err.Error(), "wrong-key") {
		t.Error("a refused key for the voices:", err)
	}
	fake.Fail(http.StatusTooManyRequests, 1)
	res, err := client(t, speechtest.Key, fake.URL).Speak(t.Context(), r)
	if !errors.Is(err, speech.ErrRefused) || errors.Is(err, speech.ErrKey) || res.Counts != (price.Counts{}) {
		t.Errorf("busy: %v %+v", err, res.Counts)
	}
}

func TestVoices(t *testing.T) {
	list, err := client(t, speechtest.Key, speechtest.New(t).URL).Voices(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(list)
	if want := `[{"ID":"en-US-GuyNeural","Languages":["en-US"]},{"ID":"en-US-JennyMultilingualNeural","Languages":["en-US","fr-FR","ja-JP"]},` +
		`{"ID":"en-US-JennyNeural","Languages":["en-US"]},{"ID":"ja-JP-NanamiNeural","Languages":["ja-JP"]},` +
		`{"ID":"zh-CN-XiaoxiaoNeural","Languages":["zh-CN"]}]`; string(got) != want {
		t.Errorf("%s", got)
	}
	// The type and the language are Azure's; the name gives the language only when Azure does not.
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`[{"ShortName":"en-US-ANeural","Locale":"en-GB","VoiceType":"Neural"},{"ShortName":"en-US-BNeural","VoiceType":"Neural"},` +
			`{"ShortName":"en-US-CNeural","Locale":"en-US","VoiceType":"NeuralHD"},{"ShortName":"en-US-EchoTurboMultilingualNeural","VoiceType":"Neural"}]`))
	})
	list, err = c.Voices(t.Context())
	got, _ = json.Marshal(list)
	if want := `[{"ID":"en-US-ANeural","Languages":["en-GB"]},{"ID":"en-US-BNeural","Languages":["en-US"]}]`; err != nil || string(got) != want {
		t.Errorf("%s %v", got, err)
	}
	c = serve(t, func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("<html>")) })
	if _, err := c.Voices(t.Context()); err == nil {
		t.Error("an answer that is no list")
	}
}

func TestNew(t *testing.T) {
	for _, r := range []string{"", "East US", "evil.example/", "a@b", strings.Repeat("a", 41)} {
		if _, err := New(Config{Key: "k", Region: r}); err == nil {
			t.Errorf("region %q", r)
		}
	}
	if _, err := New(Config{Region: "eastus"}); err == nil {
		t.Error("no key")
	}
	var host string
	hc := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		host = r.URL.Scheme + "://" + r.URL.Host + r.URL.Path
		return nil, errors.New("not sent")
	})}
	c, err := New(Config{Key: "k", Region: "eastus", HTTP: hc})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Voices(t.Context()); err == nil || host != "https://eastus.tts.speech.microsoft.com/cognitiveservices/voices/list" {
		t.Error(host, err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
