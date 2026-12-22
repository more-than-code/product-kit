package connecttest

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/oauth/connect"
	"github.com/more-than-code/product-kit/server/seal"
	"github.com/more-than-code/product-kit/server/token"
)

// Run is the Store contract. newStore is called once per subtest and returns
// an empty, isolated store.
//
// It checks: an attempt is read back once, only by its own hash, and a newer
// one replaces it; of concurrent takes one succeeds; an attempt leaves the
// connection alone; a connection is read back whole; replacing one returns
// it, and concurrent Connects lose none; End and Delete act on their own ID
// only. Then it runs a whole connection against Service: connect, reconnect,
// ended by the service, disconnect.
func Run(t *testing.T, newStore func(t *testing.T) connect.Store) {
	ctx := context.Background()

	t.Run("attempt is taken once", func(t *testing.T) {
		s := newStore(t)
		p := pending()
		must(t, s.SavePending(ctx, p))
		if got := take(t, s, token.Hash("another")); got != nil {
			t.Fatalf("another hash took %+v", got)
		}
		got := take(t, s, p.StateHash)
		if got == nil || !got.ExpiresAt.Equal(p.ExpiresAt) {
			t.Fatalf("TakePending = %+v, want %+v", got, p)
		}
		got.ExpiresAt = p.ExpiresAt // the same instant, whatever its location
		if !reflect.DeepEqual(*got, p) {
			t.Fatalf("TakePending = %+v, want %+v", got, p)
		}
		if got := take(t, s, p.StateHash); got != nil {
			t.Fatalf("taken twice: %+v", got)
		}
	})

	t.Run("newer attempt replaces", func(t *testing.T) {
		s := newStore(t)
		a, b := pending(), pending()
		must(t, s.SavePending(ctx, a))
		must(t, s.SavePending(ctx, b))
		if got := take(t, s, a.StateHash); got != nil {
			t.Fatalf("the replaced attempt was taken: %+v", got)
		}
		if got := take(t, s, b.StateHash); got == nil || got.ClientID != b.ClientID {
			t.Fatalf("the newer attempt = %+v, want %+v", got, b)
		}
	})

	t.Run("expired attempt is still returned", func(t *testing.T) {
		s := newStore(t)
		p := pending()
		p.ExpiresAt = p.ExpiresAt.Add(-time.Hour)
		must(t, s.SavePending(ctx, p))
		if take(t, s, p.StateHash) == nil {
			t.Fatal("not returned")
		}
	})

	t.Run("concurrent takes", func(t *testing.T) {
		s := newStore(t)
		p := pending()
		must(t, s.SavePending(ctx, p))
		got := make([]*connect.Pending, 4)
		together(t, len(got), func(i int) (err error) {
			got[i], err = s.TakePending(ctx, p.StateHash)
			return err
		})
		n := 0
		for _, g := range got {
			if g != nil {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("%d calls took the attempt, want 1", n)
		}
	})

	t.Run("connection is read back", func(t *testing.T) {
		s := newStore(t)
		if got := current(t, s); got != nil {
			t.Fatalf("empty store holds %+v", got)
		}
		c := connection()
		if prev, err := s.Connect(ctx, c); err != nil || prev != nil {
			t.Fatalf("first Connect = %+v, %v; want nil", prev, err)
		}
		same(t, current(t, s), c)

		p := pending() // an attempt beside a live connection
		must(t, s.SavePending(ctx, p))
		same(t, current(t, s), c)
		if take(t, s, p.StateHash) == nil {
			t.Fatal("attempt beside a connection: not taken")
		}
		same(t, current(t, s), c)
	})

	t.Run("connect returns what it replaced", func(t *testing.T) {
		s := newStore(t)
		a, b := connection(), connection()
		b.Fields = nil
		connectNew(t, s, a)
		must(t, s.End(ctx, a.ID))
		prev, err := s.Connect(ctx, b)
		must(t, err)
		a.Ended = true
		same(t, prev, a)
		same(t, current(t, s), b) // not ended, though the earlier one was
	})

	t.Run("concurrent connects", func(t *testing.T) {
		s := newStore(t)
		seen := map[string]int{}
		prev := make([]*connect.Connection, 5)
		all := make([]connect.Connection, len(prev))
		for i := range all {
			all[i] = connection()
		}
		together(t, len(prev), func(i int) (err error) {
			prev[i], err = s.Connect(ctx, all[i])
			return err
		})
		for _, p := range prev {
			if p != nil {
				seen[p.ID]++
			}
		}
		if last := current(t, s); last != nil {
			seen[last.ID]++
		}
		for _, c := range all {
			if seen[c.ID] != 1 {
				t.Fatalf("connection %s was returned or kept %d times, want 1: its token could not be revoked", c.ID, seen[c.ID])
			}
		}
	})

	t.Run("end and delete by id", func(t *testing.T) {
		s := newStore(t)
		must(t, s.End(ctx, "none"))
		must(t, s.Delete(ctx, "none"))
		c := connection()
		connectNew(t, s, c)
		must(t, s.End(ctx, "none"))
		must(t, s.End(ctx, ""))
		must(t, s.Delete(ctx, "none"))
		must(t, s.Delete(ctx, ""))
		same(t, current(t, s), c)
		must(t, s.End(ctx, c.ID))
		must(t, s.End(ctx, c.ID))
		c.Ended = true
		same(t, current(t, s), c)
		must(t, s.Delete(ctx, c.ID))
		if got := current(t, s); got != nil {
			t.Fatalf("after Delete: %+v", got)
		}
		must(t, s.Delete(ctx, c.ID))
		connectNew(t, s, connection())
	})

	t.Run("whole connection", func(t *testing.T) { flow(t, newStore(t)) })
}

// flow is one connection's life over store, against the kit's OAuth server.
func flow(t *testing.T, store connect.Store) {
	ctx := context.Background()
	svc := NewService(t)
	box, err := seal.Parse("k1:AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8")
	must(t, err)
	s, err := connect.New(connect.Config{
		Name: "contract", Issuer: svc.URL, ResourcePath: ResourcePath, Scope: Scope, ClientName: "Contract test",
		RedirectURL: "https://product.example/connections/callback", Fields: []string{ProjectField}, Box: box, Store: store,
	})
	must(t, err)
	status := func(want connect.Status, project string) {
		t.Helper()
		in, err := s.Status(ctx)
		if err != nil || in.Status != want || in.Fields[ProjectField] != project {
			t.Fatalf("Status = %+v, %v; want %s %q", in, err, want, project)
		}
	}
	connectTo := func(project string) connect.Token {
		t.Helper()
		to, err := s.Start(ctx, "session")
		must(t, err)
		_, err = s.Callback(ctx, "session", svc.Approve(t, to, project).Query())
		must(t, err)
		status(connect.Connected, project)
		tok, err := s.Token(ctx)
		must(t, err)
		if !svc.Live(tok.Secret()) {
			t.Fatal("the service does not take the stored token")
		}
		return tok
	}
	status(connect.Disconnected, "")
	first := connectTo("One")
	second := connectTo("Two")
	if svc.Live(first.Secret()) {
		t.Fatal("the replaced token is still live at the service")
	}
	must(t, s.MarkEnded(ctx, first.ID)) // a late 401 for the replaced token
	status(connect.Connected, "Two")
	must(t, s.MarkEnded(ctx, second.ID))
	status(connect.Ended, "Two")
	third := connectTo("Three")
	revoked, err := s.Disconnect(ctx)
	must(t, err)
	if !revoked || svc.Live(third.Secret()) {
		t.Fatal("Disconnect did not revoke the token")
	}
	status(connect.Disconnected, "")
}

func pending() connect.Pending {
	return connect.Pending{
		StateHash: token.Hash(token.New("")), ClientID: token.New("mcl_"),
		SealedVerifier: "v1.k1." + token.New(""), ExpiresAt: time.Now().Add(time.Minute).UTC().Truncate(time.Second),
	}
}

func connection() connect.Connection {
	return connect.Connection{
		ID: token.New(""), ClientID: token.New("mcl_"), SealedToken: "v1.k1." + token.New(""),
		Fields:      map[string]string{ProjectField: `Tutored "ü" ☂`},
		ConnectedAt: time.Now().UTC().Truncate(time.Second),
	}
}

func same(t *testing.T, got *connect.Connection, want connect.Connection) {
	t.Helper()
	if got == nil || !got.ConnectedAt.Equal(want.ConnectedAt) || len(got.Fields) != len(want.Fields) {
		t.Fatalf("connection = %+v, want %+v", got, want)
	}
	g := *got
	g.ConnectedAt = want.ConnectedAt
	if len(want.Fields) == 0 { // nil and empty alike
		g.Fields = want.Fields
	}
	if !reflect.DeepEqual(g, want) {
		t.Fatalf("connection = %+v, want %+v", got, want)
	}
}

func take(t *testing.T, s connect.Store, hash []byte) *connect.Pending {
	t.Helper()
	p, err := s.TakePending(context.Background(), hash)
	must(t, err)
	return p
}

func current(t *testing.T, s connect.Store) *connect.Connection {
	t.Helper()
	c, err := s.Connection(context.Background())
	must(t, err)
	return c
}

func connectNew(t *testing.T, s connect.Store, c connect.Connection) {
	t.Helper()
	_, err := s.Connect(context.Background(), c)
	must(t, err)
}

// together runs f n times at once.
func together(t *testing.T, n int, f func(i int) error) {
	t.Helper()
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = f(i)
		}()
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		must(t, err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
