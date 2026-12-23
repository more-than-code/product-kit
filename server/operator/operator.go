// Package operator says who a product's operators are: its own staff, who may do what no organization
// role allows, such as reviewing a catalog every organization shares or blocking a person.
//
// It is a flag on the person, never an organization role. The product names its first operators in a
// setting, by the identity a sign-in proved (provider and the provider's id), never by login or
// email: those can pass to someone else. A person signing in with a named identity gets the flag
// once. Taking it away is remembered, so a later sign-in does not give it back.
//
// The product owns the column and its SQL (a Store, checked by operatortest.Run), the routes and the
// pages.
package operator

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// Identity is who a sign-in provider says a person is, as in account.Identity.
type Identity struct {
	Provider string // "github", "google"
	Subject  string // the provider's own id for the person, which never changes hands
}

var (
	provider = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	// subject takes no "@", so an email address is refused.
	subject = regexp.MustCompile(`^[A-Za-z0-9._|-]{1,255}$`)
	number  = regexp.MustCompile(`^[1-9][0-9]{0,29}$`)
)

func (id Identity) check() error {
	switch {
	case !provider.MatchString(id.Provider) || !subject.MatchString(id.Subject):
		return errors.New("operator: an identity is a provider and its id for the person, such as github:1234567, never an email address")
	case (id.Provider == "github" || id.Provider == "google") && !number.MatchString(id.Subject):
		return fmt.Errorf("operator: a %s identity is the account's number, never a login or an email address", id.Provider)
	}
	return nil
}

// ParseIdentities reads a setting such as "github:1234567,google:104857600123456789012": provider:id, with
// commas between. An empty setting names nobody. An error does not repeat the setting; let it stop
// the server's start.
func ParseIdentities(setting string) ([]Identity, error) {
	if strings.TrimSpace(setting) == "" {
		return nil, nil
	}
	var ids []Identity
	for part := range strings.SplitSeq(setting, ",") {
		p, s, _ := strings.Cut(strings.TrimSpace(part), ":")
		id := Identity{Provider: p, Subject: s}
		if err := id.check(); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// ErrNotOperator refuses a person who is not an operator.
var ErrNotOperator = errors.New("operator: only an operator may do this")

// CodeNotOperator is the refusal code, the same in every product.
const CodeNotOperator = "forbidden"

// Status is the HTTP status and error code for a refusal of this package; ok is false for any other
// error, which is the server's own fault (a 500).
func Status(err error) (status int, code string, ok bool) {
	if errors.Is(err, ErrNotOperator) {
		return http.StatusForbidden, CodeNotOperator, true
	}
	return 0, "", false
}

// Store is the product's storage: one column on its people, which is unset, true or false. Unset
// means nobody decided yet. operatortest.Run checks a real store against these rules.
type Store interface {
	// Grant makes the person an operator if their flag is unset, and changes nothing when it is true
	// or false, in one atomic step. It reports whether they are an operator now: false for a person
	// whose flag was taken away, and for one who does not exist.
	Grant(ctx context.Context, personID string) (bool, error)

	// Is reports whether the person is an operator: false for an unset flag, and for a person who
	// does not exist.
	Is(ctx context.Context, personID string) (bool, error)
}

// Service knows the named identities. Safe for concurrent use.
type Service struct {
	store Store
	named []Identity
}

// New returns a Service whose first operators are the people with the named identities. None is
// allowed: then nobody becomes an operator by signing in.
func New(store Store, named []Identity) (*Service, error) {
	if store == nil {
		return nil, errors.New("operator: a Store is required")
	}
	for _, id := range named {
		if err := id.check(); err != nil {
			return nil, err
		}
	}
	return &Service{store: store, named: slices.Clone(named)}, nil
}

// Named reports whether the setting names the identity. A product that takes new people by invitation
// only lets a named person in without one, or a new server would have nobody to invite the first.
func (s *Service) Named(id Identity) bool { return slices.Contains(s.named, id) }

// SignedIn gives the flag to a person who signed in with a named identity, unless it was taken away
// from them. Call it at every sign-in, once the person is stored, so it also reaches someone who had
// an account before the setting named them. id is what the provider's handshake answered, never
// anything from the request. On an error, refuse the sign-in or log it; the next sign-in tries again.
func (s *Service) SignedIn(ctx context.Context, personID string, id Identity) error {
	if personID == "" || !s.Named(id) {
		return nil
	}
	_, err := s.store.Grant(ctx, personID)
	return err
}

// Is reports whether the person is an operator now, for what a page shows. personID is the signed-in
// person's, and "" is nobody. It is false beside any error.
func (s *Service) Is(ctx context.Context, personID string) (bool, error) {
	if personID == "" {
		return false, nil
	}
	is, err := s.store.Is(ctx, personID)
	return is && err == nil, err
}

// Check is nil for an operator and ErrNotOperator for anyone else. Call it before every operator
// action. Any other error means the flag could not be read, and the action must not go on.
func (s *Service) Check(ctx context.Context, personID string) error {
	is, err := s.Is(ctx, personID)
	if err == nil && !is {
		err = ErrNotOperator
	}
	return err
}
