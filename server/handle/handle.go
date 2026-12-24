// Package handle holds the rules for the unique name of an account or an
// organization in a product, written like a GitHub login.
//
// Accounts and organizations share one set of names, because an account is the
// organization a person gets at sign-up. A name belongs to one organization
// and does not pass to another, also after a rename or when the organization is
// deleted: an old name stays its organization's own. The one exception is a
// Verifier's: an organization that proves a name is its own takes it from an
// unverified holder, after a notice, and nobody takes it from there. Some names
// are reserved. A product may ask GitHub too, and then a name that is a GitHub
// account goes only to the person who proved that login by signing in with it.
//
// The product owns the table and its SQL (a Store, checked by handletest.Run),
// the routes, the page and its words. Names are unique within one product.
package handle

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/ratelimit"
)

const (
	// MaxLen is the longest name.
	MaxLen = 39
	// RenameInterval is the least time between two renames of one organization. Its first name is not
	// a rename.
	RenameInterval = 30 * 24 * time.Hour
)

// CheckRule is how many names one person may ask for, keyed by the person's id. The product takes a
// slot before Check or Rename, since each call may cost a read of GitHub's API.
var CheckRule = ratelimit.Rule{Kind: "name-check", Window: time.Hour, Limit: 10}

// The refusals. Status gives each its answer.
var (
	ErrInvalid = errors.New("handle: a name is 1 to 39 letters, digits and single hyphens, with no hyphen at either end")
	// ErrUnavailable is one error for a reserved name and a held one, so the answer does not say
	// whether an organization has or had the name.
	ErrUnavailable = errors.New("handle: the name is not available")
	ErrOnGitHub    = errors.New("handle: the name is a GitHub account, and the person has not proved it is theirs")
	// ErrUnchecked: GitHub could not be asked, so the name is not given. It wraps the reason.
	ErrUnchecked = errors.New("handle: the name could not be checked on GitHub")
	ErrNotOwner  = errors.New("handle: only an owner renames the organization")
)

// TooSoon refuses a rename within RenameInterval of the last one.
type TooSoon struct{ After time.Time } // when the next rename is possible

func (e *TooSoon) Error() string {
	return "handle: the next rename is possible from " + e.After.UTC().Format(time.RFC3339)
}

// The refusal codes, the same in every product.
const (
	CodeInvalid       = "invalid_input"
	CodeUnavailable   = "name_unavailable"
	CodeOnGitHub      = "name_on_github"
	CodeUnchecked     = "unavailable"
	CodeNotOwner      = "forbidden"
	CodeRenameTooSoon = "rename_too_soon"
)

// Status is the HTTP status and error code for a refusal of this package; ok is false for any other
// error, which is the server's own fault (a 500).
func Status(err error) (status int, code string, ok bool) {
	var soon *TooSoon
	switch {
	case errors.Is(err, ErrInvalid):
		return http.StatusBadRequest, CodeInvalid, true
	case errors.Is(err, ErrUnavailable):
		return http.StatusConflict, CodeUnavailable, true
	case errors.Is(err, ErrOnGitHub):
		return http.StatusConflict, CodeOnGitHub, true
	case errors.Is(err, ErrUnchecked):
		return http.StatusServiceUnavailable, CodeUnchecked, true
	case errors.Is(err, ErrNotOwner):
		return http.StatusForbidden, CodeNotOwner, true
	case errors.As(err, &soon):
		return http.StatusConflict, CodeRenameTooSoon, true
	}
	return verifyStatus(err)
}

var form = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Clean is name as it is stored, trimmed and in lower case, or ErrInvalid.
func Clean(name string) (string, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if len(n) > MaxLen || !form.MatchString(n) {
		return "", ErrInvalid
	}
	return n, nil
}

// reserved are the names no organization takes by itself in any product: the product family's own,
// words that claim a status, and words used in links and commands.
var reserved = []string{
	"more-than-code", "morethancode", "deploybot", "defect-drainer", "defectdrainer", "product-kit", "productkit",
	"briefed", "tutored",
	"official", "verified", "trusted", "staff", "admin", "administrator", "root", "system", "support", "security",
	"team", "community", "public", "private", "everyone", "anonymous", "default",
	"api", "www", "mcp", "console", "ingest", "catalog", "registry", "skills", "skill", "org", "orgs", "organization",
	"user", "users", "me", "new", "settings", "login", "signin", "docs", "help", "null", "none", "undefined",
}

// lookAlike reads digits as the letters they pass for, and i as l, so 1, i and l are all l.
var lookAlike = strings.NewReplacer("0", "o", "1", "l", "3", "e", "5", "s", "i", "l")

// Reserved reports whether a clean name is reserved in every product: one of the shared list, or
// Skill Forge's own name or a look-alike of it.
func Reserved(name string) bool {
	read := lookAlike.Replace(name)
	bare := strings.ReplaceAll(read, "-", "")
	return read == "skf" || strings.HasPrefix(read, "skf-") || bare == "skf" || bare == "skfcloud" ||
		strings.HasPrefix(bare, "sklllforge") || slices.Contains(reserved, name)
}

// State is what the Store knows about a name.
type State int

const (
	Held State = iota // another organization's, now or earlier, or held by Hold
	Own               // this organization's own, now or earlier
	Free
)

// Store is the product's storage: its table and its SQL. Names arrive clean. Every method is one
// atomic step, also against other calls running at the same time; a unique key on the name settles
// two people asking for one name. The Store knows nothing about reserved names or GitHub.
// handletest.Run checks a real store against these rules.
type Store interface {
	// Look says what name is to the organization, and changes nothing. With orgID "" it is for an
	// organization not made yet: Held or Free. Otherwise it refuses first what Rename would:
	// ErrNotOwner when the person does not own the organization or there is none with that id, and
	// *TooSoon, except for the current name.
	Look(ctx context.Context, personID, orgID, name string) (State, error)

	// Rename makes name the organization's current one. In this order: ErrNotOwner as in Look; nil
	// and no change when it is the current name; *TooSoon when the last rename was less than
	// RenameInterval ago; ErrUnavailable when the name is Held. The name before stays the
	// organization's own. An organization's first name is not a rename, and going back to an old name
	// is one. A refusal changes nothing.
	Rename(ctx context.Context, personID, orgID, name string) error

	// Hold keeps a name from every organization, for good: only a Verifier gives it away. It changes
	// nothing when the name is an organization's own or held already.
	Hold(ctx context.Context, name string) error
}

// Config is a product's choices.
type Config struct {
	Store Store
	// Reserved are the product's own reserved names, beside the shared ones.
	Reserved []string
	// GitHub reports whether a name is an account on GitHub, a person's or an organization's: false
	// only when GitHub said there is none, and an error for any other answer.
	GitHub func(ctx context.Context, name string) (bool, error)
	// SkipGitHub gives names without asking GitHub, for a product where a name that is somebody
	// else's GitHub account misleads nobody. Set this or GitHub, not both.
	SkipGitHub bool
}

// Service decides who gets which name. Safe for concurrent use.
type Service struct {
	store    Store
	reserved []string
	gitHub   func(ctx context.Context, name string) (bool, error)
}

// New checks c and returns its Service.
func New(c Config) (*Service, error) {
	if c.Store == nil {
		return nil, errors.New("handle: a Store is required")
	}
	if (c.GitHub == nil) != c.SkipGitHub {
		return nil, errors.New("handle: set GitHub or SkipGitHub, and not both")
	}
	for _, name := range c.Reserved {
		if clean, err := Clean(name); err != nil || clean != name {
			return nil, fmt.Errorf("handle: reserved name %q is not written as a name", name)
		}
	}
	return &Service{store: c.Store, reserved: slices.Clone(c.Reserved), gitHub: c.GitHub}, nil
}

// Ask is a person asking for a name.
type Ask struct {
	PersonID string
	// OrgID is the organization to rename; "" for one not made yet.
	OrgID string
	Name  string
	// GitHubLogin is the login the person proved by signing in with GitHub, "" when they did not.
	// Take it from the session's account, never from the request, and bind it to GitHub's numeric user
	// id: a login given up on GitHub can pass to someone else.
	GitHubLogin string
	// Operator is one of the product's own staff, who may give a reserved name or a GitHub account's,
	// never a held one.
	Operator bool
}

// Check returns a.Name clean when the person could take it now, else the refusal. It keeps nothing.
// Use it before making an organization: the product then stores the organization and its name in one
// transaction, and answers ErrUnavailable when someone else was faster. At sign-up, ask for the login;
// after a refusal make the organization without a name, and let the person pick one.
func (s *Service) Check(ctx context.Context, a Ask) (string, error) {
	name, err := Clean(a.Name)
	if err != nil {
		return "", err
	}
	state, err := s.store.Look(ctx, a.PersonID, a.OrgID, name)
	if err != nil {
		return "", err
	}
	switch {
	case state == Own:
		return name, nil
	case state != Free, !a.Operator && (Reserved(name) || slices.Contains(s.reserved, name)):
		return "", ErrUnavailable
	case a.Operator, s.gitHub == nil, strings.EqualFold(a.GitHubLogin, name):
		return name, nil
	}
	exists, err := s.gitHub(ctx, name)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnchecked, err)
	}
	if exists {
		return "", ErrOnGitHub
	}
	return name, nil
}

// Rename gives the organization a.OrgID its first name, a new one, or an old one of its own, and
// returns the name as stored. Owner only, once in RenameInterval.
func (s *Service) Rename(ctx context.Context, a Ask) (string, error) {
	if a.OrgID == "" {
		return "", errors.New("handle: Rename needs an organization")
	}
	name, err := s.Check(ctx, a)
	if err != nil {
		return "", err
	}
	if err := s.store.Rename(ctx, a.PersonID, a.OrgID, name); err != nil {
		return "", err
	}
	return name, nil
}

// Hold keeps a name from every organization, for good: the name of someone outside the product whose
// work it shows, such as a GitHub owner. It does nothing when the name is taken already.
func (s *Service) Hold(ctx context.Context, name string) error {
	name, err := Clean(name)
	if err != nil {
		return err
	}
	return s.store.Hold(ctx, name)
}
