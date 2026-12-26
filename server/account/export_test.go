package account

import "reflect"

// SetHasher replaces scrypt in tests, so they can count hash calls (the
// equal-work rule) and run fast.
func (s *Service) SetHasher(hash func(string) (string, error), verify func(plain, stored string) bool) {
	s.hash, s.verify = hash, verify
}

// DisplayName is the name a registration stores.
var DisplayName = displayName

// Rules is every rule of l.
func (l *Limits) Rules() []*Rule { return l.rules() }

// LimitCount is how many limits there are.
func LimitCount() int { return reflect.TypeFor[Limits]().NumField() }
