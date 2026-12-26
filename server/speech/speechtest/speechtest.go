// Package speechtest has a pretend speech service for a product's tests: it answers as OpenAI,
// Google and Azure do, with silent MP3s. Import it from tests, or from a test program of their own;
// never from the product's server.
package speechtest

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// Key is the only key the pretend service takes.
const Key = "speechtest-key"

// Heard is one request to speak that had the right key.
type Heard struct {
	Service string // "OpenAI", "Google" or "Azure"
	Text    string
	Voice   string
	// Language is what was sent as the language; OpenAI is sent none.
	Language string
}

// Fake is the pretend service: an http.Handler for the connections to OpenAI, Google and Azure at
// the same address. The zero value works, so a test program can serve one with http.ListenAndServe on
// loopback.
type Fake struct {
	// URL is the address for the connections' BaseURL, set by New.
	URL string

	mu      sync.Mutex
	heard   []Heard
	misread int
	fail    int
	status  int
}

// New starts a pretend service that ends with the test.
func New(t testing.TB) *Fake {
	t.Helper()
	f := &Fake{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	f.URL = srv.URL
	return f
}

// Misread makes the next n answers of OpenAI say other words than the text. The connection asks twice,
// so 1 is a text read at the second try and 2 is speech.ErrMisread.
func (f *Fake) Misread(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.misread = n
}

// Fail refuses the next n requests with an HTTP status, such as 429 or 500.
func (f *Fake) Fail(status, n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.fail = status, n
}

// Heard are the requests to speak so far, oldest first, the refused ones and each try included.
func (f *Fake) Heard() []Heard {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Heard(nil), f.heard...)
}

// Length is how long the pretend service speaks a text: a tenth of a second for each character, and at
// least a second.
func Length(text string) time.Duration {
	return max(time.Second, time.Duration(utf8.RuneCountInString(text))*100*time.Millisecond)
}

// frameTime is one frame's length in Silence.
const frameTime = 24 * time.Millisecond

// Silence is a silent MP3 of length d, rounded up to whole frames of 24 ms.
func Silence(d time.Duration) []byte {
	// An MPEG 2 layer III frame: 32 kbit/s, 24 kHz, mono, 96 bytes. All its other bytes are zero, which
	// is no sound.
	frame := make([]byte, 96)
	copy(frame, []byte{0xFF, 0xF3, 0x44, 0xC0})
	return bytes.Repeat(frame, int((d+frameTime-1)/frameTime))
}

// voices are the pretend service's answer to Google's voice list. One is not Chirp 3 HD, as most of
// Google's are not.
var voices = []map[string]any{
	{"name": "ja-JP-Chirp3-HD-Aoede", "languageCodes": []string{"ja-JP"}},
	{"name": "en-US-Standard-A", "languageCodes": []string{"en-US"}},
	{"name": "en-US-Chirp3-HD-Charon", "languageCodes": []string{"en-US"}},
	{"name": "en-US-Chirp3-HD-Aoede", "languageCodes": []string{"en-US"}},
	{"name": "cmn-CN-Chirp3-HD-Aoede", "languageCodes": []string{"cmn-CN"}},
	{"name": "fr-FR-Chirp3-HD-Aoede", "languageCodes": []string{"fr-FR"}},
}

// azureVoices are the pretend service's answer to Azure's voice list, one HD voice among them.
var azureVoices = []map[string]any{
	{"ShortName": "zh-CN-XiaoxiaoNeural", "Locale": "zh-CN", "VoiceType": "Neural", "Status": "GA"},
	{"ShortName": "en-US-JennyNeural", "Locale": "en-US", "VoiceType": "Neural", "Status": "GA"},
	{"ShortName": "en-US-Ava:DragonHDLatestNeural", "Locale": "en-US", "VoiceType": "NeuralHD", "Status": "GA"},
	{"ShortName": "en-US-JennyMultilingualNeural", "Locale": "en-US", "SecondaryLocaleList": []string{"en-US", "fr-FR", "ja-JP"},
		"VoiceType": "Neural", "Status": "GA"},
	{"ShortName": "en-US-GuyNeural", "Locale": "en-US", "VoiceType": "Neural", "Status": "GA"},
	{"ShortName": "ja-JP-NanamiNeural", "Locale": "ja-JP", "VoiceType": "Neural", "Status": "GA"},
}

// ServeHTTP answers POST /v1/chat/completions as OpenAI, GET /v1/voices and POST /v1/text:synthesize as
// Google, and GET /cognitiveservices/voices/list and POST /cognitiveservices/v1 as Azure.
func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + r.URL.Path {
	case "POST /v1/chat/completions":
		f.openAI(w, r)
	case "GET /v1/voices":
		if r.Header.Get("X-Goog-Api-Key") != Key {
			googleBadKey(w)
		} else if status := f.failing(); status != 0 {
			googleError(w, status, "")
		} else {
			answer(w, http.StatusOK, map[string]any{"voices": voices})
		}
	case "POST /v1/text:synthesize":
		f.google(w, r)
	case "GET /cognitiveservices/voices/list":
		if r.Header.Get(azureKey) != Key {
			azureError(w, http.StatusUnauthorized)
		} else if status := f.failing(); status != 0 {
			azureError(w, status)
		} else {
			answer(w, http.StatusOK, azureVoices)
		}
	case "POST /cognitiveservices/v1":
		f.azure(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (f *Fake) openAI(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int, code string) {
		answer(w, status, map[string]any{"error": map[string]any{"message": "refused by speechtest", "type": "invalid_request_error", "code": code}})
	}
	if r.Header.Get("Authorization") != "Bearer "+Key {
		refuse(http.StatusUnauthorized, "invalid_api_key")
		return
	}
	var req struct {
		Model      string
		Modalities []string
		Audio      struct{ Voice, Format string }
		Messages   []struct{ Role, Content string }
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model == "" || strings.Join(req.Modalities, " ") != "text audio" ||
		req.Audio.Voice == "" || req.Audio.Format != "mp3" || len(req.Messages) == 0 {
		refuse(http.StatusBadRequest, "invalid_value")
		return
	}
	text := req.Messages[len(req.Messages)-1].Content
	f.hear(Heard{Service: "OpenAI", Text: text, Voice: req.Audio.Voice})
	if status := f.failing(); status != 0 {
		refuse(status, "")
		return
	}
	f.mu.Lock()
	if f.misread > 0 {
		f.misread--
		text = "Sure, here is my answer."
	}
	f.mu.Unlock()
	audio := int(Length(text) / (50 * time.Millisecond)) // 20 tokens a second, as OpenAI counts
	answer(w, http.StatusOK, map[string]any{
		"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"role": "assistant",
			"audio": map[string]any{"data": Silence(Length(text)), "transcript": text}}}},
		"usage": map[string]any{"prompt_tokens": 200, "completion_tokens": audio + 10,
			"completion_tokens_details": map[string]any{"audio_tokens": audio}},
	})
}

func (f *Fake) google(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Goog-Api-Key") != Key {
		googleBadKey(w)
		return
	}
	var req struct {
		Input       struct{ Text string }
		Voice       struct{ LanguageCode, Name string }
		AudioConfig struct{ AudioEncoding string }
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Input.Text == "" || len(req.Input.Text) > 5000 ||
		req.Voice.LanguageCode == "" || !strings.HasPrefix(req.Voice.Name, req.Voice.LanguageCode+"-") || req.AudioConfig.AudioEncoding != "MP3" {
		googleError(w, http.StatusBadRequest, "")
		return
	}
	f.hear(Heard{Service: "Google", Text: req.Input.Text, Voice: req.Voice.Name, Language: req.Voice.LanguageCode})
	if status := f.failing(); status != 0 {
		googleError(w, status, "")
		return
	}
	answer(w, http.StatusOK, map[string]any{"audioContent": Silence(Length(req.Input.Text))})
}

const azureKey = "Ocp-Apim-Subscription-Key"

func (f *Fake) azure(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(azureKey) != Key {
		azureError(w, http.StatusUnauthorized)
		return
	}
	if r.Header.Get("Content-Type") != "application/ssml+xml" {
		azureError(w, http.StatusUnsupportedMediaType)
		return
	}
	var req struct {
		XMLName xml.Name `xml:"http://www.w3.org/2001/10/synthesis speak"`
		Version string   `xml:"version,attr"`
		Lang    string   `xml:"http://www.w3.org/XML/1998/namespace lang,attr"`
		Voice   struct {
			Name string `xml:"name,attr"`
			Text string `xml:",chardata"`
		} `xml:"voice"`
	}
	if xml.NewDecoder(r.Body).Decode(&req) != nil || req.Version != "1.0" || req.Lang == "" || req.Voice.Name == "" ||
		req.Voice.Text == "" || r.UserAgent() == "" || !strings.HasSuffix(r.Header.Get("X-Microsoft-OutputFormat"), "-mp3") {
		azureError(w, http.StatusBadRequest)
		return
	}
	f.hear(Heard{Service: "Azure", Text: req.Voice.Text, Voice: req.Voice.Name, Language: req.Lang})
	if status := f.failing(); status != 0 {
		azureError(w, status)
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	_, _ = w.Write(Silence(Length(req.Voice.Text)))
}

// azureError has a status and no body, as Azure's refusals of a request to speak can be.
func azureError(w http.ResponseWriter, status int) { w.WriteHeader(status) }

func (f *Fake) hear(h Heard) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heard = append(f.heard, h)
}

// failing is the status to refuse this request with, or 0.
func (f *Fake) failing() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail == 0 {
		return 0
	}
	f.fail--
	return f.status
}

// googleBadKey is Google's real answer to a wrong key: 400, not 401.
func googleBadKey(w http.ResponseWriter) { googleError(w, http.StatusBadRequest, "API_KEY_INVALID") }

func googleError(w http.ResponseWriter, status int, reason string) {
	details := []any{}
	if reason != "" {
		details = append(details, map[string]string{"@type": "type.googleapis.com/google.rpc.ErrorInfo", "reason": reason})
	}
	answer(w, status, map[string]any{"error": map[string]any{"code": status, "message": "refused by speechtest", "status": "INVALID_ARGUMENT", "details": details}})
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
