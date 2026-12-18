// Package skillstore keeps versioned skill and system-prompt text in a
// product's own database and loads the live version, so a product changes
// its prompts by moving a pin instead of shipping a release.
//
// A product stores each version of a skill once (its text, extra files such
// as a rubric, where it came from and a SHA-256 over all of it) and pins one
// version per skill as live. Loader reads the pinned version, checks its
// hash and keeps it for about a minute, so a new pin takes effect on every
// instance within a minute and without a redeploy. Rolling back is pinning
// the older version again: versions are never overwritten or deleted here.
//
// When there is no pin, the store fails or a stored hash does not match, the
// product's embedded copy (the text in its code today) is used, and the
// reason is logged with the skill and version only, never the text.
//
// The product owns the Store, its tables, which skills it stores, the
// private layer it appends after the Skill Forge text, and how its operator
// pins a version. Text from the Skill Forge registry goes through
// FromRegistry, which checks it against the registry's lock, before Put.
// Postgres tables for the Store could be:
//
//	create table skill_versions (
//	    skill      text        not null,
//	    version    text        not null,
//	    source     text        not null default '',  -- e.g. skill-forge@<registry commit>
//	    content    text        not null,
//	    files      jsonb       not null default '{}', -- extra files, name to text
//	    sha256     text        not null,
//	    created_at timestamptz not null default now(),
//	    primary key (skill, version)
//	);
//
//	create table skill_pins (
//	    skill     text        primary key,
//	    version   text        not null,
//	    pinned_at timestamptz not null default now(),
//	    foreign key (skill, version) references skill_versions (skill, version)
//	);
//
// with Put an insert ... on conflict do nothing followed, when nothing was
// inserted, by a read of the stored sha256 (ErrConflict when it differs);
// Pin an upsert of skill_pins (a foreign key violation is ErrNotFound);
// Pinned a join of the two; and Versions a select ordered by created_at
// desc. skillstoretest.Run checks a Store against these rules.
package skillstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
)

// Errors a Store or Loader answers with.
var (
	// ErrNotFound: Pinned for a skill with no pin, or Pin for a version
	// that is not stored.
	ErrNotFound = errors.New("skillstore: not found")
	// ErrConflict: Put of a skill and version already stored with other
	// text. A version is never overwritten; store the change as a new one.
	ErrConflict = errors.New("skillstore: version already stored with other text")
	// ErrUnknown: Get of a skill with no usable stored version and no
	// embedded copy.
	ErrUnknown = errors.New("skillstore: unknown skill")
	// ErrInvalid: a Version with no skill or version, or a file name that
	// is empty or holds a NUL or a line break.
	ErrInvalid = errors.New("skillstore: invalid version")
)

// Version is one stored version of a skill.
type Version struct {
	// Skill names the skill, such as "cv-authoring".
	Skill string
	// Version is the skill's version, such as Skill Forge's "0.3.1".
	Version string
	// Source says where the text came from, such as
	// "skill-forge@<registry commit>"; empty for the product's own text.
	Source string
	// Content is the main text (a skill's SKILL.md, or a system prompt).
	Content string
	// Files are extra files by name, such as a rubric JSON. Nil when none.
	Files map[string]string
	// SHA256 is Digest of Content and Files, in hex. NewVersion sets it.
	SHA256 string
	// CreatedAt is when the Store kept it; the Store sets it.
	CreatedAt time.Time
}

// NewVersion is a Version with its SHA256 set. Files may be nil.
func NewVersion(skill, version, source, content string, files map[string]string) (Version, error) {
	if skill == "" || version == "" {
		return Version{}, fmt.Errorf("%w: skill and version are required", ErrInvalid)
	}
	for name := range files {
		if name == "" || strings.ContainsAny(name, "\x00\r\n") {
			return Version{}, fmt.Errorf("%w: file name %q", ErrInvalid, name)
		}
	}
	return Version{
		Skill: skill, Version: version, Source: source, Content: content,
		Files: files, SHA256: Digest(content, files),
	}, nil
}

// Digest is the hex SHA-256 a Version carries: over "content", a NUL and
// the hex SHA-256 of content, then for each file in byte order of its name
// a line break, the name, a NUL and the hex SHA-256 of its text.
func Digest(content string, files map[string]string) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("content\x00" + hexSum(content))
	for _, name := range names {
		b.WriteString("\n" + name + "\x00" + hexSum(files[name]))
	}
	return hexSum(b.String())
}

func hexSum(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// Verify reports whether v's SHA256 matches its Content and Files.
func (v Version) Verify() bool { return v.SHA256 == Digest(v.Content, v.Files) }

// Store keeps the versions and pins, shared by every instance. The product
// implements it over its own tables.
type Store interface {
	// Put stores v. Storing the same skill, version and SHA256 again is not
	// an error; the same skill and version with another SHA256 is
	// ErrConflict, and the stored one stays.
	Put(ctx context.Context, v Version) error
	// Pin makes version the live one for skill, ErrNotFound when that
	// version is not stored.
	Pin(ctx context.Context, skill, version string) error
	// Pinned is the live version of skill, ErrNotFound when it has no pin.
	Pinned(ctx context.Context, skill string) (Version, error)
	// Versions lists every stored version of skill, newest first; none is
	// an empty list.
	Versions(ctx context.Context, skill string) ([]Version, error)
}

// DefaultTTL is how long Loader keeps a loaded skill.
const DefaultTTL = time.Minute

// Why Get used the embedded copy (Loaded.Fallback).
const (
	FallbackNoPin        = "no_pin"
	FallbackStoreError   = "store_error"
	FallbackHashMismatch = "hash_mismatch"
)

// Loaded is Get's answer.
type Loaded struct {
	Version
	// Live is true when the text is the pinned version from the Store, and
	// false when it is the embedded copy.
	Live bool
	// Fallback says why the embedded copy was used (FallbackNoPin,
	// FallbackStoreError or FallbackHashMismatch); empty when Live.
	Fallback string
}

// Loader loads the live version of each skill, with the product's embedded
// copies as the fallback. Set Store; a Loader is safe for concurrent use and
// must not be copied after first use.
type Loader struct {
	// Store holds the versions and pins.
	Store Store
	// Embedded are the product's in-code copies by skill, used when the
	// Store has no usable version. Build each with NewVersion.
	Embedded map[string]Version
	// TTL is how long a loaded skill is kept (DefaultTTL when 0).
	TTL time.Duration
	// Logger gets one line for each fallback (slog.Default when nil).
	Logger *slog.Logger
	// Now is the clock (time.Now when nil).
	Now func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	loaded  Loaded
	expires time.Time
}

// Get is the live text of skill: the pinned version when its hash checks,
// else the embedded copy, else ErrUnknown. A result, fallbacks included, is
// kept for TTL, so a pin moved in the Store is seen within TTL and a failing
// Store is asked at most once per TTL. A result after ctx ended is not kept.
func (l *Loader) Get(ctx context.Context, skill string) (Loaded, error) {
	now := l.now()
	l.mu.Lock()
	c, ok := l.cache[skill]
	l.mu.Unlock()
	if ok && now.Before(c.expires) {
		return c.loaded, nil
	}
	loaded, err := l.load(ctx, skill)
	if err != nil || ctx.Err() != nil {
		return loaded, err
	}
	l.mu.Lock()
	if l.cache == nil {
		l.cache = map[string]cached{}
	}
	l.cache[skill] = cached{loaded: loaded, expires: now.Add(l.ttl())}
	l.mu.Unlock()
	return loaded, nil
}

func (l *Loader) load(ctx context.Context, skill string) (Loaded, error) {
	v, err := l.Store.Pinned(ctx, skill)
	switch {
	case errors.Is(err, ErrNotFound):
		return l.fallback(skill, FallbackNoPin, "", slog.LevelInfo)
	case err != nil:
		if ctx.Err() != nil {
			return l.fallback(skill, FallbackStoreError, "", slog.LevelDebug)
		}
		return l.fallback(skill, FallbackStoreError, "", slog.LevelWarn)
	case v.Skill != skill || !v.Verify():
		return l.fallback(skill, FallbackHashMismatch, v.Version, slog.LevelWarn)
	}
	return Loaded{Version: v, Live: true}, nil
}

func (l *Loader) fallback(skill, reason, pinned string, level slog.Level) (Loaded, error) {
	v, ok := l.Embedded[skill]
	attrs := []any{"skill", skill, "reason", reason}
	if pinned != "" {
		attrs = append(attrs, "pinned", pinned)
	}
	if !ok {
		l.logger().Log(context.Background(), max(level, slog.LevelWarn), "skillstore: no usable version", attrs...)
		return Loaded{}, fmt.Errorf("%w: %s (%s)", ErrUnknown, skill, reason)
	}
	attrs = append(attrs, "embedded", v.Version)
	l.logger().Log(context.Background(), level, "skillstore: using the embedded copy", attrs...)
	return Loaded{Version: v, Fallback: reason}, nil
}

func (l *Loader) ttl() time.Duration {
	if l.TTL > 0 {
		return l.TTL
	}
	return DefaultTTL
}

func (l *Loader) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

func (l *Loader) logger() *slog.Logger {
	if l.Logger != nil {
		return l.Logger
	}
	return slog.Default()
}
