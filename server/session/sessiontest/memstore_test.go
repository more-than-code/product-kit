package sessiontest

import "testing"

func TestMemStoreContract(t *testing.T) {
	Run(t, func(*testing.T) Fixture {
		return Fixture{Store: NewMemStore(), UserID: "u1", OtherUserID: "u2"}
	})
}
