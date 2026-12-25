// Package versions keeps every save of a record: whole, numbered 1, 2, 3 and so on, with who saved
// it and when, and never changed afterwards.
//
// A person or an agent saves from the version they read (Save.Base). When somebody else has saved
// since, the save is refused with a *Conflict, so nobody's work is overwritten. Restoring an old
// version saves its document again as a new one, so the history is never rewritten.
//
// A Ref names one exact version by its number and its hash. A product stores the Ref a person
// approved and publishes the document that Check answers for it, and no other.
//
// The product owns the table and its SQL (a Store, checked by versionstest.Run), the routes, what a
// document holds, its states and who may approve. Nothing here checks who is calling: the product
// does, for every record, before it calls. Documents are kept as they are given, so a product
// encrypts one that holds a secret first (package seal).
package versions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Errors of Service. A stale save is a *Conflict.
var (
	ErrNotFound = errors.New("versions: no such version")
	ErrTooLarge = errors.New("versions: document too large")
	ErrNote     = fmt.Errorf("versions: the note must be text of at most %d characters", MaxNote)
	ErrAgent    = errors.New("versions: only a signed-in person restores a version")
	// ErrNotExact: the record has no version with that number and that hash.
	ErrNotExact = errors.New("versions: not the version that was named")
	// ErrTaken is Store.Insert's answer when the record has that number already.
	ErrTaken = errors.New("versions: number taken")
)

// The error codes a product answers with. Status gives the one of an error.
const (
	CodeConflict = "version_conflict" // with "version", the newest number (Conflict.Fields)
	CodeNotFound = "version_not_found"
	CodeTooLarge = "version_too_large"
	CodeNote     = "invalid_note"
	CodeAgent    = "person_required"
	CodeNotExact = "version_changed"
)

// Conflict refuses a save made from a version that is not the newest any more.
type Conflict struct {
	Newest int // the newest number now; 0 when the record has no version
}

func (c *Conflict) Error() string {
	return fmt.Sprintf("versions: saved from an old version; the newest is %d", c.Newest)
}

// Fields go beside CodeConflict in the answer.
func (c *Conflict) Fields() map[string]any { return map[string]any{"version": c.Newest} }

// Status is the HTTP status and the code of an error of Service, and false for any other error.
func Status(err error) (status int, code string, ok bool) {
	var conflict *Conflict
	switch {
	case errors.As(err, &conflict):
		return http.StatusConflict, CodeConflict, true
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound, CodeNotFound, true
	case errors.Is(err, ErrTooLarge):
		return http.StatusRequestEntityTooLarge, CodeTooLarge, true
	case errors.Is(err, ErrNote):
		return http.StatusBadRequest, CodeNote, true
	case errors.Is(err, ErrAgent):
		return http.StatusForbidden, CodeAgent, true
	case errors.Is(err, ErrNotExact):
		return http.StatusConflict, CodeNotExact, true
	}
	return 0, "", false
}

// Record is what the versions are of: the product's own kind ("role-play-pack") and id. The product
// builds it from the record it looked up for the caller, never from the request alone.
type Record struct{ Kind, ID string }

// Author is who saved: a person, or an agent for a person. It comes from the session or the token,
// never from the request.
type Author struct {
	UserID string // the person, or the person the agent acts for
	// ClientID and Client are the MCP client's key and display name; both empty for a person.
	ClientID, Client string
}

// Agent reports whether an agent did it.
func (a Author) Agent() bool { return a.ClientID != "" }

// Version is one save. It is never changed.
type Version struct {
	Record       Record
	Number       int    // from 1; for a record that had saves before, from where the product starts it
	Document     []byte // nil from List
	Size         int    // of the document, in bytes
	Hash         string // SHA-256 of the document, in lower-case hex
	Author       Author
	At           time.Time
	Note         string // what changed, or ""
	RestoredFrom int    // the number this save restored, or 0
}

// Ref names this exact version.
func (v Version) Ref() Ref { return Ref{Number: v.Number, Hash: v.Hash} }

// Ref is one exact version: the number a person sees and the hash of what they saw.
type Ref struct {
	Number int    `json:"number"`
	Hash   string `json:"hash"`
}

// Store is the product's storage: its table and its SQL. DB is what the product runs a query on, an
// interface its pool and its transaction both have, so a save can share the product's transaction.
// versionstest.Run checks a real store against these rules.
type Store[DB any] interface {
	// Newest is the record's version with the highest number, with its document, or nil.
	Newest(ctx context.Context, db DB, r Record) (*Version, error)
	// Insert stores v. When the record has v.Number already, also from a transaction that ran at the
	// same time, it stores nothing and returns ErrTaken, and db can still be used: in Postgres,
	// ON CONFLICT DO NOTHING and no row affected, not a unique violation.
	Insert(ctx context.Context, db DB, v Version) error
	// Get is one version with its document, or nil.
	Get(ctx context.Context, db DB, r Record, number int) (*Version, error)
	// List is the record's versions with a number below before, the highest first, at most limit,
	// with Size and without Document.
	List(ctx context.Context, db DB, r Record, before, limit int) ([]Version, error)
}

// MaxNote is the most characters a note has.
const MaxNote = 500

const (
	defaultMaxBytes = 1 << 20
	defaultPage     = 50
	maxPage         = 200
	maxNumber       = 1<<31 - 1 // an integer column's largest
)

// Service saves, reads and restores versions.
type Service[DB any] struct {
	Store    Store[DB]        // required
	MaxBytes int              // of a document; default 1 MiB
	Now      func() time.Time // default time.Now
}

// Save is a document to keep.
type Save struct {
	Record   Record
	Base     int // the number the editor read; 0 for the first save of a record
	Document []byte
	Author   Author
	Note     string
}

// Save keeps the document as the version after s.Base, in db: pass the transaction that also writes
// the product's own row, at read committed, so both are saved or neither is.
//
// A document that is the newest one byte for byte keeps no version: the answer is that newest
// version, and saved is false. That holds from any Base, so a retry of a save that went through is
// no conflict, nor is the same save sent twice at once. When the newest is not s.Base, the answer
// is a *Conflict and the caller rolls back.
//
// Write the product's own row only when saved is true. Otherwise the save that kept the version
// wrote it, and nothing holds other saves back: a write here could undo a newer one.
func (s *Service[DB]) Save(ctx context.Context, db DB, n Save) (v Version, saved bool, err error) {
	return s.save(ctx, db, n, 0)
}

func (s *Service[DB]) save(ctx context.Context, db DB, n Save, restoredFrom int) (Version, bool, error) {
	n.Note = strings.TrimSpace(n.Note)
	switch {
	case n.Record.Kind == "" || n.Record.ID == "":
		return Version{}, false, errors.New("versions: a save needs a record")
	case n.Author.UserID == "":
		return Version{}, false, errors.New("versions: a save needs an author")
	case len(n.Document) > s.maxBytes():
		return Version{}, false, ErrTooLarge
	case utf8.RuneCountInString(n.Note) > MaxNote || !utf8.ValidString(n.Note) || strings.ContainsRune(n.Note, 0):
		return Version{}, false, ErrNote
	}
	newest, err := s.Store.Newest(ctx, db, n.Record)
	if err != nil {
		return Version{}, false, err
	}
	hash := sum(n.Document)
	if newest != nil && newest.Hash == hash {
		return *newest, false, nil
	}
	if number(newest) != n.Base {
		return Version{}, false, &Conflict{Newest: number(newest)}
	}
	v := Version{
		Record:       n.Record,
		Number:       n.Base + 1,
		Document:     append([]byte{}, n.Document...), // never nil, which List's versions have
		Size:         len(n.Document),
		Hash:         hash,
		Author:       n.Author,
		At:           s.now(),
		Note:         n.Note,
		RestoredFrom: restoredFrom,
	}
	err = s.Store.Insert(ctx, db, v)
	if errors.Is(err, ErrTaken) { // somebody saved since Newest
		if newest, err = s.Store.Newest(ctx, db, n.Record); err != nil {
			return Version{}, false, err
		}
		if newest != nil && newest.Hash == hash { // the same save sent twice at once
			return *newest, false, nil
		}
		return Version{}, false, &Conflict{Newest: number(newest)}
	}
	if err != nil {
		return Version{}, false, err
	}
	return v, true, nil
}

// Restore is an old version to save again.
type Restore struct {
	Record Record
	Number int // the version to bring back
	Base   int // the newest number the person saw
	Author Author
	Note   string
}

// Restore saves the document of an old version as a new one, with Save's rules, and answers it with
// its document, for the product to write to its own row when saved is true. Only a person restores: an agent gets
// ErrAgent, and saves old text back through the product's own save tool.
func (s *Service[DB]) Restore(ctx context.Context, db DB, r Restore) (v Version, saved bool, err error) {
	if r.Author.Agent() {
		return Version{}, false, ErrAgent
	}
	old, err := s.Get(ctx, db, r.Record, r.Number)
	if err != nil {
		return Version{}, false, err
	}
	return s.save(ctx, db, Save{Record: r.Record, Base: r.Base, Document: old.Document, Author: r.Author, Note: r.Note}, r.Number)
}

// Get is one version with its document, or ErrNotFound.
func (s *Service[DB]) Get(ctx context.Context, db DB, r Record, number int) (Version, error) {
	v, err := s.find(ctx, db, r, number)
	if err != nil {
		return Version{}, err
	}
	if v == nil {
		return Version{}, ErrNotFound
	}
	return *v, nil
}

// find does not ask the store for a number that no version can have, which its column may refuse.
func (s *Service[DB]) find(ctx context.Context, db DB, r Record, number int) (*Version, error) {
	if number < 1 || number > maxNumber {
		return nil, nil
	}
	return s.Store.Get(ctx, db, r, number)
}

// Page is a part of a record's history.
type Page struct {
	Versions []Version // the newest first, without documents
	Next     int       // pass it as before for the older ones; 0 when there are none
}

// List is the record's history, the newest first, from the version below before (0: from the
// newest), at most limit (default 50, never more than 200).
func (s *Service[DB]) List(ctx context.Context, db DB, r Record, before, limit int) (Page, error) {
	if before <= 0 || before > maxNumber {
		before = maxNumber
	}
	if limit <= 0 {
		limit = defaultPage
	}
	limit = min(limit, maxPage)
	found, err := s.Store.List(ctx, db, r, before, limit+1)
	if err != nil {
		return Page{}, err
	}
	p := Page{Versions: slices.Clip(found)}
	if len(found) > limit {
		p.Versions = found[:limit]
		p.Next = found[limit-1].Number
	}
	return p, nil
}

// Check answers the version ref names, with its document, or ErrNotExact when the record has none
// with that number and hash or its document is not the one that was hashed. Call it when a person
// approves, with the Ref their page showed, and again when the product publishes; publish the
// document it answers. Whether ref still has to be the newest version is the product's rule.
func (s *Service[DB]) Check(ctx context.Context, db DB, r Record, ref Ref) (Version, error) {
	v, err := s.find(ctx, db, r, ref.Number)
	if err != nil {
		return Version{}, err
	}
	if v == nil || v.Hash != ref.Hash || sum(v.Document) != ref.Hash {
		return Version{}, ErrNotExact
	}
	return *v, nil
}

func (s *Service[DB]) maxBytes() int {
	if s.MaxBytes > 0 {
		return s.MaxBytes
	}
	return defaultMaxBytes
}

// now is in whole microseconds, as Postgres keeps time.
func (s *Service[DB]) now() time.Time {
	if s.Now != nil {
		return s.Now().Truncate(time.Microsecond)
	}
	return time.Now().Truncate(time.Microsecond)
}

func number(v *Version) int {
	if v == nil {
		return 0
	}
	return v.Number
}

func sum(document []byte) string {
	h := sha256.Sum256(document)
	return hex.EncodeToString(h[:])
}
