// Package speech turns a text into spoken audio: a text, a language and a voice in; an MP3, its length
// and what the service charged for out. openai, google and azure are the connections, and speechtest has a
// pretend service for a product's tests.
//
// The product keeps what is its own: which voice it picks, the audio, the jobs, the screens, and the
// prices (price rows of its own, by Result.Model).
package speech

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/usage/price"
)

var (
	// ErrText is a text that cannot be spoken: blank, or longer than the service takes. Nothing was
	// sent.
	ErrText = errors.New("speech: the text is blank or too long")
	// ErrVoice is a voice the connection does not have, or one that does not speak the language.
	// Nothing was sent.
	ErrVoice = errors.New("speech: no such voice for this language")
	// ErrMisread is a voice that would not read the text as written, however often it was asked.
	ErrMisread = errors.New("speech: the model did not read the text as written")
	// ErrAudio is an answer whose audio is not an MP3.
	ErrAudio = errors.New("speech: the service's audio is not an MP3")
	// ErrRefused is any answer other than success. errors.As finds the Refusal.
	ErrRefused = errors.New("speech: the service refused the request")
	// ErrKey is an ErrRefused because of the key: it is wrong, or it may not use this service.
	ErrKey = errors.New("speech: the service refused the key")
)

// Refusal is a service's answer other than success. It holds no key, text or address, so it can be
// logged.
type Refusal struct {
	Service string // "OpenAI", "Google" or "Azure"
	Status  int    // the HTTP status
	Code    string // the service's own code, such as invalid_api_key; may be empty
	Key     bool   // the key is the reason (ErrKey)
}

func (e *Refusal) Error() string {
	return strings.TrimSpace(fmt.Sprintf("speech: %s answered %d %s", e.Service, e.Status, e.Code))
}

// Is finds ErrRefused, and ErrKey when the key is the reason.
func (e *Refusal) Is(target error) bool {
	return target == ErrRefused || (target == ErrKey && e.Key)
}

// Speaker is a connection to one speech service. It is safe for concurrent use.
type Speaker interface {
	// Speak reads r.Text aloud. Look at the Result's Counts also when there is an error: the service
	// charges for an answer that was thrown away.
	Speak(ctx context.Context, r Request) (Result, error)
	// Voices are the voices to offer. Google's and Azure's lists are a request to
	// them, so keep them a while.
	Voices(ctx context.Context) ([]Voice, error)
}

// Request is one text to read aloud.
type Request struct {
	Text string
	// Language is the text's language as a BCP 47 tag, such as "ja" or "en-US". A voice that does not
	// speak it is ErrVoice. Empty is not checked.
	Language string
	// Voice is a Voice's ID.
	Voice string
}

// Result is the audio and what it used.
type Result struct {
	MP3 []byte
	// Length is how long MP3 plays, in whole milliseconds.
	Length time.Duration
	// Model is the model that spoke, for usage.Row and the product's price row.
	Model string
	// Counts are what the service charges for: tokens (OpenAI, thrown-away tries included) or
	// characters (Google, and Azure, which counts a Chinese character twice). They are zero when it charged nothing, and also when its answer never
	// arrived, since nobody then knows.
	Counts price.Counts
}

// Voice is a voice of a service.
type Voice struct {
	ID string
	// Languages are the BCP 47 tags the voice speaks. None means any language.
	Languages []string
}

// Speaks says whether the voice speaks language, whatever the region: a voice for en-US speaks "en"
// and "en-GB". Norwegian is "no" or "nb". Chinese is "cmn" (Mandarin) or "yue" (Cantonese) at Google:
// "zh" finds both, "zh-HK" and "zh-MO" find Cantonese, and "zh-CN", "zh-TW", "zh-SG" and "zh-Hans" find
// Mandarin.
func (v Voice) Speaks(language string) bool {
	if len(v.Languages) == 0 {
		return true
	}
	asked := spoken(language)
	if asked == "" {
		return false
	}
	for _, l := range v.Languages {
		if has := spoken(l); has == asked || macro[has] == asked || macro[asked] == has {
			return true
		}
	}
	return false
}

// macro is the broader tag that is often written for a language.
var macro = map[string]string{"cmn": "zh", "yue": "zh", "nb": "no"}

// spoken is a tag's language without script and region, except that they tell which Chinese it is.
func spoken(tag string) string {
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(tag, "_", "-")), "-")
	if parts[0] != "zh" {
		return parts[0]
	}
	is := func(p string) bool { return slices.Contains(parts, p) }
	switch {
	case is("hk") || is("mo"):
		return "yue"
	case is("cn") || is("tw") || is("sg") || is("hans"):
		return "cmn"
	}
	return "zh"
}
