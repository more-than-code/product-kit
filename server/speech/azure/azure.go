// Package azure reads a text aloud with Azure Speech, in its neural voices. They are made to read, so
// nothing checks the words, as openai has to.
//
// The requests follow Microsoft's REST reference for text to speech, read on 2026-12-26 (learn.microsoft.com,
// azure/ai-services/speech-service/rest-text-to-speech), and its Speech SDK 1.53.0 for the host, the
// headers, the output format and the voice list. The service answered 401 to a wrong key on both routes.
package azure

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/more-than-code/product-kit/server/speech"
	"github.com/more-than-code/product-kit/server/speech/internal/call"
	"github.com/more-than-code/product-kit/server/usage/price"
)

const (
	// Model is Result.Model, for the product's price row (price.UnitChars). Azure's API has no name for
	// it beyond the kind of voice, Neural, so this one is the kit's.
	Model = "azure-neural"
	// MaxText is the longest text in characters. A longer one is speech.ErrText. The limit is the kit's:
	// Azure's is maxLength of audio, whatever the text.
	MaxText = 2000

	// maxLength is the most audio Azure makes for one request, and margin is how close to it counts as
	// cut, since the cut need not be on a whole frame.
	maxLength = 10 * time.Minute
	margin    = 2 * time.Second
	// format is 24 kHz, as the voices are.
	format = "audio-24khz-96kbitrate-mono-mp3"
)

// Config is one Azure Speech resource.
type Config struct {
	// Key is one of the resource's two keys. Secret.
	Key string
	// Region is the resource's region, such as "eastus". A key works in its own region only. Not
	// needed with BaseURL.
	Region string
	// BaseURL is another address for the API, without /cognitiveservices, for tests and for Azure's
	// separate clouds (China, US government); empty is the region's. http only on loopback. Refusing one
	// in production is the product's.
	BaseURL string
	// HTTP is the client to use; nil is one that gives a request 5 minutes. Redirects are never
	// followed.
	HTTP *http.Client
}

// Client is a speech.Speaker.
type Client struct{ call *call.Client }

var _ speech.Speaker = (*Client)(nil)

// The region becomes part of the host that gets the key.
var region = regexp.MustCompile(`^[a-z0-9]{1,40}$`)

// New checks c and sends nothing.
func New(c Config) (*Client, error) {
	if c.BaseURL == "" && !region.MatchString(c.Region) {
		return nil, errors.New("azure: Region is required, as Azure writes it in addresses, such as eastus")
	}
	own := "https://" + c.Region + ".tts.speech.microsoft.com"
	cl, err := call.New("Azure", c.BaseURL, own, "Ocp-Apim-Subscription-Key", "", c.Key, c.HTTP)
	if err != nil {
		return nil, err
	}
	return &Client{call: cl}, nil
}

// Voices asks Azure for the neural voices of the region, by name. A voice there is one speaker in one
// language; a multilingual one speaks more. The HD voices and OpenAI's are left out, since the price of
// the others does not cover them.
func (c *Client) Voices(ctx context.Context) ([]speech.Voice, error) {
	raw, err := c.call.Do(ctx, http.MethodGet, "/cognitiveservices/voices/list", nil, nil)
	if err != nil {
		return nil, err
	}
	var list []struct {
		ShortName, Locale, VoiceType string
		SecondaryLocaleList          []string
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("speech: Azure's answer cannot be read: %w", err)
	}
	var out []speech.Voice
	for _, v := range list {
		voice, ok := parseVoice(v.ShortName)
		if !ok || v.VoiceType != "Neural" {
			continue
		}
		if v.Locale != "" {
			voice.Languages = []string{v.Locale}
		}
		for _, l := range v.SecondaryLocaleList {
			if !slices.Contains(voice.Languages, l) {
				voice.Languages = append(voice.Languages, l)
			}
		}
		out = append(out, voice)
	}
	slices.SortFunc(out, func(a, b speech.Voice) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// voiceName is a neural voice's name: its language, then its speaker, as in en-US-JennyNeural and
// zh-CN-liaoning-XiaobeiNeural. The HD voices have a colon or end in HD, and have another price.
var voiceName = regexp.MustCompile(`^([a-z]{2,3}(?:-[A-Za-z0-9]+)+)-[A-Za-z0-9]+Neural$`)

// openAI is a voice OpenAI made for Azure, as in en-US-AlloyTurboMultilingualNeural. Azure's price page
// says its neural price is not for these.
var openAI = regexp.MustCompile(`-(?:Alloy|Echo|Fable|Nova|Onyx|Shimmer)(?:Turbo)?Multilingual|Turbo`)

// parseVoice is a neural voice from its name, with the language the name gives.
func parseVoice(name string) (speech.Voice, bool) {
	m := voiceName.FindStringSubmatch(name)
	if m == nil || openAI.MatchString(name) {
		return speech.Voice{}, false
	}
	return speech.Voice{ID: name, Languages: []string{m[1]}}, true
}

// Speak returns r.Text read aloud, in the language of the voice. The name of a multilingual voice does
// not tell its other languages, so such a voice is sent any Language, and Azure hears it from the text.
// The Counts are the characters Azure bills; see billed.
func (c *Client) Speak(ctx context.Context, r speech.Request) (speech.Result, error) {
	res := speech.Result{Model: Model}
	if strings.TrimSpace(r.Text) == "" || utf8.RuneCountInString(r.Text) > MaxText {
		return res, speech.ErrText
	}
	voice, ok := parseVoice(r.Voice)
	if !ok || (r.Language != "" && !strings.Contains(r.Voice, "Multilingual") && !voice.Speaks(r.Language)) {
		return res, speech.ErrVoice
	}
	mp3, err := c.call.Do(ctx, http.MethodPost, "/cognitiveservices/v1", ssml(voice, r.Text), map[string]string{
		"Content-Type":             "application/ssml+xml",
		"X-Microsoft-OutputFormat": format,
		"User-Agent":               "product-kit", // Azure requires a name
	})
	if err != nil {
		return res, err
	}
	res.Counts = price.Counts{Chars: billed(r.Text)}
	length, err := speech.Length(mp3)
	if err != nil {
		return res, err
	}
	if length > maxLength-margin {
		return res, fmt.Errorf("speech: Azure's audio reached its limit of %v, so its end may be missing", maxLength)
	}
	res.MP3, res.Length = mp3, length
	return res, nil
}

// ssml is the request: the text in the voice, with no other markup. The text is escaped, so it cannot
// add any. The voice's name and language hold only what voiceName lets through.
func ssml(v speech.Voice, text string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, `<speak version="1.0" xmlns="http://www.w3.org/2001/10/synthesis" xml:lang="%s"><voice name="%s">`, v.Languages[0], v.ID)
	_ = xml.EscapeText(&b, []byte(text)) // a bytes.Buffer never fails
	b.WriteString(`</voice></speak>`)
	return b.Bytes()
}

// billed is the characters Azure charges for: all of the text, spaces and punctuation included, and a
// Chinese character twice, in Japanese and Korean too. The speak and voice tags are free.
func billed(text string) int64 {
	var n int64
	for _, r := range text {
		n++
		if unicode.Is(unicode.Han, r) {
			n++
		}
	}
	return n
}
