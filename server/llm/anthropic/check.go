package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// The errors of CheckKey, for errors.Is.
var (
	// ErrKeyRefused: Anthropic will not serve this key now. It is wrong, revoked or
	// expired, or the key is right and its account is on hold, has a billing problem or
	// has reached a spending limit that its owner set.
	ErrKeyRefused = errors.New("anthropic: the key is refused")
	// ErrModelUnavailable: the key works, but not with this model. Anthropic gives
	// the same answer for a model that does not exist.
	ErrModelUnavailable = errors.New("anthropic: the model is not available to this key")
	// ErrUnavailable: nothing is known about the key, because Anthropic did not
	// answer, was too busy or limits the key's rate for now. Try again later.
	ErrUnavailable = errors.New("anthropic: the key could not be checked")
)

const checkTimeout = 5 * time.Second

// CheckKey asks Anthropic whether client's key works with the model modelID, a
// model id or an alias. It reads that one model's entry, so it sends no message
// and costs nothing. Use it before a key that a person typed is stored.
//
// It asks once and waits five seconds at most, whatever client's own options are.
// The error is one of ErrKeyRefused, ErrModelUnavailable and ErrUnavailable, with
// the status when there is one. It holds neither the key nor Anthropic's own words,
// so it can be logged. When ctx ended, it is ErrUnavailable and ctx's error.
//
// A pass says that the key may read the model's entry, not that a message will be
// answered: an account without credit, a spending limit that is reached, a rate
// limit or a model that needs data retention shows only when a message is sent.
//
// Trim the key first: one with a line break in it can't be sent, which is
// ErrUnavailable.
func CheckKey(ctx context.Context, client sdk.Client, modelID string) error {
	if modelID == "" {
		return errors.New("anthropic: CheckKey needs a model id")
	}
	asking, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	model, err := client.Models.Get(asking, modelID, sdk.ModelGetParams{}, option.WithMaxRetries(0))
	if err == nil {
		switch {
		case model == nil || model.ID == "": // some other server's 200
			return ErrUnavailable
		case model.Lifecycle == sdk.ModelInfoLifecycleRetired: // still listed, no longer served
			return ErrModelUnavailable
		}
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
	}
	var answer *sdk.Error
	if !errors.As(err, &answer) {
		return ErrUnavailable
	}
	kind := ErrKeyRefused
	switch status := answer.StatusCode; {
	case !fromAnthropic(answer): // a proxy on the way
		kind = ErrUnavailable
	case status == http.StatusNotFound:
		kind = ErrModelUnavailable
	case status == http.StatusRequestTimeout, status == http.StatusConflict,
		status == http.StatusTooManyRequests, status >= http.StatusInternalServerError:
		kind = ErrUnavailable
	}
	return fmt.Errorf("%w (status %d)", kind, answer.StatusCode)
}

// fromAnthropic says whether an error answer has the shape of Anthropic's own.
func fromAnthropic(answer *sdk.Error) bool {
	var body struct {
		Type string `json:"type"`
	}
	return json.Unmarshal([]byte(answer.RawJSON()), &body) == nil && body.Type == "error"
}
