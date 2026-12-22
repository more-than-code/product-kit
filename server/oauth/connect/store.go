package connect

import (
	"context"
	"time"
)

// Store is the product's storage for one connection: its own table, of which
// this connection needs one row. Every method is one atomic step;
// connecttest.Run checks that against the product's real store.
//
// It holds a hash and sealed values only, never a token, state or verifier.
type Store interface {
	// SavePending stores the unfinished attempt, in place of any earlier one.
	// The connection does not change.
	SavePending(ctx context.Context, p Pending) error
	// TakePending returns the attempt with this StateHash and removes it, in
	// one step: of two concurrent calls one gets it. With no such attempt it
	// returns nil and removes nothing. It returns an expired attempt too; the
	// kit checks ExpiresAt.
	TakePending(ctx context.Context, stateHash []byte) (*Pending, error)
	// Connection returns the stored connection, or nil when there is none.
	Connection(ctx context.Context) (*Connection, error)
	// Connect stores c in place of any earlier connection and returns the
	// one it replaced, or nil, in one step: of concurrent calls no two
	// return the same one and none is lost, so each can be revoked.
	Connect(ctx context.Context, c Connection) (previous *Connection, err error)
	// End sets Ended on the connection with this ID. With another or no
	// connection it does nothing, with no error.
	End(ctx context.Context, id string) error
	// Delete removes the connection with this ID. With another or no
	// connection it does nothing, with no error. An unfinished attempt may
	// stay or go.
	Delete(ctx context.Context, id string) error
}

// Pending is an unfinished attempt, from Start until Callback.
type Pending struct {
	StateHash      []byte // 32 bytes
	ClientID       string
	SealedVerifier string
	ExpiresAt      time.Time
}

// Connection is the stored connection.
type Connection struct {
	ID          string // names this connection; a new one for each Connect
	ClientID    string // the client the token was issued to, for revoking it
	SealedToken string
	Fields      map[string]string // Config.Fields, and the granted scopes; a JSON column suits it
	ConnectedAt time.Time         // whole seconds, UTC
	Ended       bool
}
