// Package live tells an open page that something it shows has changed, so the page reads it again
// through the product's own API.
//
// The server pushes a signal and nothing else: "topic T changed, stamp S". No record text ever
// travels on the push channel, so the channel needs no permission rules of its own beyond who may
// listen, and a leak of it shows nothing. The web half is the `live` entry of the kit's web
// package.
//
// There are two Publishers. A Hub is for a product that one long-running process serves: the
// process holds the streams itself. Supabase is for a product on short-lived functions, where an
// open stream is billed: the browser listens to Supabase Realtime and the server sends one request
// per change.
//
// The product owns which writes publish, the topics, who may listen, and the read a signal leads
// to. A signal can be lost (a push that failed, a page that was offline), so nothing may depend on
// one: the page also reads when it connects and on a slow timer.
package live

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
)

// Publisher tells the pages that watch topic that it changed. Call it after the write is
// committed: a page that reads before the commit reads the old state and is not told again.
//
// stamp is an opaque version of what changed, such as a row's id, or "" for none. The page gets it
// with the signal. It is not secret, so never put record text or anything about a person in it.
//
// An error means open pages may update late, never that the write failed: log it and answer the
// request as usual.
type Publisher interface {
	Publish(ctx context.Context, topic, stamp string) error
}

const (
	maxTopic = 200
	maxStamp = 64
)

// Errors of Publish for a caller's mistake.
var (
	ErrTopic = errors.New("live: a topic is 1 to 200 printable ASCII characters without spaces")
	ErrStamp = errors.New("live: a stamp is at most 64 printable ASCII characters without spaces")
)

func check(topic, stamp string) error {
	if topic == "" || len(topic) > maxTopic || !printable(topic) {
		return ErrTopic
	}
	if len(stamp) > maxStamp || !printable(stamp) {
		return ErrStamp
	}
	return nil
}

func printable(s string) bool {
	for i := range len(s) {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

// Topics makes topic names nobody can guess, for a channel anyone may join (Supabase). The server
// gives a page the name in an answer the page was allowed to read. A Hub checks each listener
// instead, so it can use readable names such as "project:12".
type Topics struct{ secret []byte }

// NewTopics takes the product's secret, at least 32 bytes that serve nothing else. Changing it
// renames every topic: open pages stop hearing signals until they are loaded again.
func NewTopics(secret []byte) (*Topics, error) {
	if len(secret) < 32 {
		return nil, errors.New("live: the topic secret must be at least 32 bytes")
	}
	return &Topics{secret: append([]byte(nil), secret...)}, nil
}

// Name is the topic for parts, such as ("chat", userID, session): the same parts always give the
// same name. Put the user in the parts when only that user may listen.
func (t *Topics) Name(parts ...string) string {
	mac := hmac.New(sha256.New, t.secret)
	var size [8]byte
	for _, p := range parts {
		// The length first, so ("ab", "c") and ("a", "bc") differ.
		binary.BigEndian.PutUint64(size[:], uint64(len(p)))
		mac.Write(size[:])
		mac.Write([]byte(p))
	}
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
