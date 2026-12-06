package authservertest

import (
	"sync"
	"testing"
)

// The in-memory store meets the contract it ships with.
func TestMemStoreContract(t *testing.T) {
	Run(t, func(t *testing.T) Fixture[string] {
		var mu sync.Mutex
		members := map[string]bool{"usr_1/org_1": true}
		m := NewMemStore[string]()
		m.Access = func(user, org string) bool { mu.Lock(); defer mu.Unlock(); return members[user+"/"+org] }
		return Fixture[string]{
			Store: m, UserID: "usr_1", Reach: "org_1",
			RemoveAccess: func(*testing.T) { mu.Lock(); delete(members, "usr_1/org_1"); mu.Unlock() },
			AccessLive: func(_ *testing.T, h []byte) bool {
				_, ok := m.Lookup(h)
				return ok
			},
		}
	})
}
