// Package google reads a text aloud with Google Cloud Text-to-Speech, in its Chirp 3 HD voices. They
// are made to read, so nothing checks the words, as openai has to.
//
// The requests follow Google's own definition of the API, texttospeech.googleapis.com/$discovery/rest
// ?version=v1, revision 20261214.
package google

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/more-than-code/product-kit/server/speech"
	"github.com/more-than-code/product-kit/server/speech/internal/call"
	"github.com/more-than-code/product-kit/server/usage/price"
)

const (
	// Model is Result.Model, for the product's price row (price.UnitChars). Google's API has no name
	// for the kind of voice, so this one is the kit's.
	Model = "chirp3-hd"
	// MaxText is the longest text in bytes. A longer one is speech.ErrText.
	MaxText = 5000

	// chirp is in the middle of each voice's name, after its language: en-US-Chirp3-HD-Charon.
	chirp = "-Chirp3-HD-"
)

// Config is one Google Cloud API key.
type Config struct {
	// Key is an API key of a project with the Text-to-Speech API on. Restrict it to that API. Secret.
	Key string
	// BaseURL is another address for the API, without /v1, for tests; empty is Google's. http only on
	// loopback. Refusing one in production is the product's.
	BaseURL string
	// HTTP is the client to use; nil is one that gives a request 5 minutes. Redirects are never
	// followed.
	HTTP *http.Client
}

// Client is a speech.Speaker.
type Client struct{ call *call.Client }

var _ speech.Speaker = (*Client)(nil)

// New checks c and sends nothing.
func New(c Config) (*Client, error) {
	// The key goes in a header and never in the address, which errors and proxies write down.
	cl, err := call.New("Google", c.BaseURL, "https://texttospeech.googleapis.com", "X-Goog-Api-Key", "", c.Key, c.HTTP)
	if err != nil {
		return nil, err
	}
	return &Client{call: cl}, nil
}

// Voices asks Google for its Chirp 3 HD voices, by name. A voice there is one speaker in one language.
// Google's other kinds of voice are left out, since they have other prices.
func (c *Client) Voices(ctx context.Context) ([]speech.Voice, error) {
	raw, err := c.call.Do(ctx, http.MethodGet, "/v1/voices", nil, nil)
	if err != nil {
		return nil, err
	}
	var list struct {
		Voices []struct {
			Name          string   `json:"name"`
			LanguageCodes []string `json:"languageCodes"`
		} `json:"voices"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("speech: Google's answer cannot be read: %w", err)
	}
	var out []speech.Voice
	for _, v := range list.Voices {
		if voice, ok := parseVoice(v.Name); ok {
			if len(v.LanguageCodes) > 0 {
				voice.Languages = v.LanguageCodes
			}
			out = append(out, voice)
		}
	}
	slices.SortFunc(out, func(a, b speech.Voice) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// parseVoice is a Chirp 3 HD voice from its name, with the language the name gives.
func parseVoice(name string) (speech.Voice, bool) {
	language, speaker, ok := strings.Cut(name, chirp)
	return speech.Voice{ID: name, Languages: []string{language}}, ok && language != "" && speaker != ""
}

// Speak returns r.Text read aloud, in the language of the voice. The Counts are the text's characters,
// spaces included, as Google bills them.
func (c *Client) Speak(ctx context.Context, r speech.Request) (speech.Result, error) {
	res := speech.Result{Model: Model}
	if strings.TrimSpace(r.Text) == "" || len(r.Text) > MaxText {
		return res, speech.ErrText
	}
	voice, ok := parseVoice(r.Voice)
	if !ok || (r.Language != "" && !voice.Speaks(r.Language)) {
		return res, speech.ErrVoice
	}
	body, err := json.Marshal(map[string]any{
		"input":       map[string]string{"text": r.Text},
		"voice":       map[string]string{"languageCode": voice.Languages[0], "name": voice.ID},
		"audioConfig": map[string]string{"audioEncoding": "MP3"},
	})
	if err != nil {
		return res, err
	}
	raw, err := c.call.Do(ctx, http.MethodPost, "/v1/text:synthesize", body, nil)
	if err != nil {
		return res, err
	}
	res.Counts = price.Counts{Chars: int64(utf8.RuneCountInString(r.Text))}
	var out struct {
		AudioContent []byte `json:"audioContent"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return res, fmt.Errorf("speech: Google's answer cannot be read: %w", err)
	}
	if res.Length, err = speech.Length(out.AudioContent); err != nil {
		return res, err
	}
	res.MP3 = out.AudioContent
	return res, nil
}
