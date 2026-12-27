package accounttest

import (
	"testing"

	"github.com/more-than-code/product-kit/server/session/sessiontest"
)

func TestMemStoreContract(t *testing.T) {
	Run(t, func(*testing.T) Fixture {
		sessions := sessiontest.NewMemStore()
		store := NewMemStore(sessions)
		return Fixture{Store: store, Sessions: sessions, Limits: store, WithoutPassword: true, EmailSignIn: true}
	})
}
