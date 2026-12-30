package connect_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/more-than-code/product-kit/server/oauth/connect"
	"github.com/more-than-code/product-kit/server/oauth/connect/connecttest"
	"github.com/more-than-code/product-kit/server/seal"
)

// keyService stands in for a product's key service. Its values open nowhere
// else, and it can fail or stay silent.
type keyService struct {
	box    *seal.Box
	err    error // every call fails with it
	silent bool  // every call waits until its context ends
	calls  []string
}

const kmsForm = "kms1:"

func newKeyService(t *testing.T) *keyService { return &keyService{box: box(t, "ks:"+keyB)} }

func (k *keyService) answer(ctx context.Context, call string) error {
	k.calls = append(k.calls, call)
	if k.silent {
		<-ctx.Done()
	}
	if k.err != nil {
		return k.err
	}
	return ctx.Err()
}

func (k *keyService) Seal(ctx context.Context, secret, binding string) (string, error) {
	if err := k.answer(ctx, "seal"); err != nil {
		return "", err
	}
	return kmsForm + k.box.Seal(secret, binding), nil
}

func (k *keyService) Open(ctx context.Context, sealed, binding string) (string, error) {
	if err := k.answer(ctx, "open"); err != nil {
		return "", err
	}
	v, ok := strings.CutPrefix(sealed, kmsForm)
	if !ok {
		return "", seal.ErrOpen
	}
	return k.box.Open(v, binding)
}

func withLock(k *keyService) func(*connect.Config) {
	return func(c *connect.Config) { c.Box, c.Lock = nil, k }
}

var errDown = errors.New("key service down")

func TestLockContract(t *testing.T) { connecttest.RunLock(t, newKeyService(t)) }

func TestLockSealsAndOpens(t *testing.T) {
	svc := connecttest.NewService(t)
	k := newKeyService(t)
	e := newEnv(t, svc.URL, withLock(k))
	to := e.start(t)
	if !slices.Equal(k.calls, []string{"seal"}) {
		t.Fatalf("Start called the lock %v, want one seal of the verifier", k.calls)
	}
	if _, err := e.Callback(ctx, sess, svc.Approve(t, to, "One").Query()); err != nil {
		t.Fatal(err)
	}
	e.want(t, connect.Connected)
	first, err := e.Token(ctx)
	if err != nil || !svc.Live(first.Secret()) {
		t.Fatalf("Token: %v", err)
	}
	if c, _ := e.store.Connection(ctx); !strings.HasPrefix(c.SealedToken, kmsForm) {
		t.Fatal("the stored token is not the lock's")
	}
	second := e.connect(t, svc, "Two")
	if svc.Live(first.Secret()) {
		t.Fatal("connecting again did not revoke the earlier token")
	}
	if revoked, err := e.Disconnect(ctx); err != nil || !revoked || svc.Live(second.Secret()) {
		t.Fatalf("Disconnect = %v, %v", revoked, err)
	}

	// A value that the lock says will never open is Ended, as with a Box.
	e.connect(t, svc, "Three")
	k.box = box(t, "ks:"+keyA)
	e.want(t, connect.Ended)
	if _, err := e.Token(ctx); !errors.Is(err, connect.ErrNotConnected) || errors.Is(err, connect.ErrLock) {
		t.Fatalf("Token with the lock's key lost: %v", err)
	}
}

func TestLockDoesNotAnswer(t *testing.T) {
	svc := connecttest.NewService(t)
	k := newKeyService(t)
	e := newEnv(t, svc.URL, withLock(k))
	tok := e.connect(t, svc, "One")
	stored, _ := e.store.Connection(ctx)
	unfinished := svc.Approve(t, e.start(t), "Two").Query()

	k.err = errDown
	_, startErr := e.Start(ctx, sess)
	_, callbackErr := e.Callback(ctx, sess, unfinished)
	_, statusErr := e.Status(ctx)
	_, tokenErr := e.Token(ctx)
	_, resealErr := e.Reseal(ctx, *stored)
	for name, err := range map[string]error{
		"Start": startErr, "Callback": callbackErr, "Status": statusErr, "Token": tokenErr, "Reseal": resealErr,
	} {
		if !errors.Is(err, connect.ErrLock) || !errors.Is(err, errDown) ||
			errors.Is(err, connect.ErrNotConnected) || errors.Is(err, connect.ErrState) || errors.Is(err, connect.ErrService) {
			t.Errorf("%s: %v, want ErrLock around the lock's own error", name, err)
		}
	}
	if strings.Contains(e.log.String(), "does not open") {
		t.Error("logged as a lost key")
	}

	// It answers again: nothing was lost.
	k.err = nil
	e.want(t, connect.Connected)
	if now, err := e.Token(ctx); err != nil || now.ID != tok.ID || !svc.Live(now.Secret()) {
		t.Fatalf("the connection changed: %v", err)
	}

	// Disconnect still ends the use of it, and says that the token was not revoked.
	k.err = errDown
	if revoked, err := e.Disconnect(ctx); err != nil || revoked {
		t.Fatalf("Disconnect = %v, %v; want false, nil", revoked, err)
	}
	k.err = nil
	e.want(t, connect.Disconnected)
	if out := e.log.String(); !strings.Contains(out, "token not revoked") || strings.Contains(out, tok.Secret()) {
		t.Errorf("log %q", out)
	}
}

// failOn makes one call of the lock fail, counted from now.
type failOn struct {
	*keyService
	n int
}

func (f *failOn) fail() bool { f.n--; return f.n == 0 }

func (f *failOn) Seal(ctx context.Context, secret, binding string) (string, error) {
	if f.fail() {
		return "", errDown
	}
	return f.keyService.Seal(ctx, secret, binding)
}

func (f *failOn) Open(ctx context.Context, sealed, binding string) (string, error) {
	if f.fail() {
		return "", errDown
	}
	return f.keyService.Open(ctx, sealed, binding)
}

func TestLockFailsDuringCallback(t *testing.T) {
	f := newFake(t)
	k := &failOn{keyService: newKeyService(t)}
	e := newEnv(t, f.URL, func(c *connect.Config) { c.Box, c.Lock = nil, k })
	if _, err := e.finish(t); err != nil {
		t.Fatal(err)
	}
	before, _ := e.store.Connection(ctx)

	// Start seals, Callback opens the verifier, then seals the token: that
	// one fails after the service has issued the token.
	k.n = 3
	if _, err := e.finish(t); !errors.Is(err, connect.ErrLock) {
		t.Fatalf("Callback: %v, want ErrLock", err)
	}
	if len(f.revokes) != 1 || f.revokes[0].Get("token") != fakeToken {
		t.Fatalf("%d revokes, want the unstored token's", len(f.revokes))
	}
	if now, _ := e.store.Connection(ctx); now == nil || now.ID != before.ID {
		t.Fatal("the earlier connection changed")
	}

	// The new token is stored, and only the replaced one can't be opened.
	k.n = 4
	if _, err := e.finish(t); err != nil {
		t.Fatal(err)
	}
	if now, _ := e.store.Connection(ctx); now.ID == before.ID || len(f.revokes) != 1 {
		t.Fatal("not connected, or a token was revoked that could not be opened")
	}
	if out := e.log.String(); !strings.Contains(out, "token not revoked") || !strings.Contains(out, "replaced") || strings.Contains(out, "SECRET") {
		t.Errorf("log %q", out)
	}
}

func TestSilentLockIsNotWaitedForForever(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := newKeyService(t)
		k.silent = true
		e := newEnv(t, "https://api.example.com", withLock(k))
		if _, err := e.store.Connect(ctx, connect.Connection{ID: "c1", ClientID: "c", SealedToken: kmsForm}); err != nil {
			t.Fatal(err)
		}
		// synctest fails the test when the call has no limit of its own.
		if _, err := e.Token(context.Background()); !errors.Is(err, connect.ErrLock) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Token: %v, want ErrLock around the deadline", err)
		}
	})
}

func TestBrowserGoingAwayLosesNothingWithALock(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL, withLock(newKeyService(t)))
	q := svc.Approve(t, e.start(t), "One").Query()
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.Callback(gone, sess, q); err != nil {
		t.Fatal(err)
	}
	e.want(t, connect.Connected)
}

func TestChangeOverFromBoxToLock(t *testing.T) {
	svc := connecttest.NewService(t)
	old := newEnv(t, svc.URL)
	tok := old.connect(t, svc, "One")
	unfinished := svc.Approve(t, old.start(t), "Two").Query()

	k := newKeyService(t)
	reopen := func(change func(*connect.Config)) *env {
		return newEnv(t, svc.URL, change, func(c *connect.Config) { c.Store = old.store })
	}
	both := reopen(func(c *connect.Config) { c.Lock = k })
	both.want(t, connect.Connected)
	if now, err := both.Token(ctx); err != nil || now.Secret() != tok.Secret() {
		t.Fatalf("the Box's token does not open beside a Lock: %v", err)
	}
	if len(k.calls) != 0 {
		t.Errorf("the lock was asked for the Box's own value: %v", k.calls)
	}

	// Moved without connecting again; then the Box can go.
	c, _ := old.store.Connection(ctx)
	sealed, err := both.Reseal(ctx, *c)
	if err != nil || !strings.HasPrefix(sealed, kmsForm) {
		t.Fatalf("Reseal: %v", err)
	}
	c.SealedToken = sealed
	pending, _ := old.store.Connect(ctx, *c)
	if pending == nil || pending.ID != c.ID {
		t.Fatal("the stored connection changed meanwhile")
	}
	only := reopen(withLock(k))
	if now, err := only.Token(ctx); err != nil || now.Secret() != tok.Secret() || now.ID != tok.ID {
		t.Fatalf("after Reseal, without the Box: %v", err)
	}
	both.want(t, connect.Connected)

	// An attempt begun before the change-over finishes after it, under the Lock.
	if _, err := both.Callback(ctx, sess, unfinished); err != nil {
		t.Fatal(err)
	}
	only.want(t, connect.Connected)
	if svc.Live(tok.Secret()) {
		t.Error("the replaced token was not revoked")
	}
	old.want(t, connect.Ended) // the Box alone does not open the Lock's value
}

func TestReseal(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL)
	tok := e.connect(t, svc, "One")
	c, _ := e.store.Connection(ctx)
	with := func(keys string) *env {
		return newEnv(t, svc.URL, func(cf *connect.Config) { cf.Box, cf.Store = box(t, keys), e.store })
	}
	sealed, err := with("k2:"+keyB+",k1:"+keyA).Reseal(ctx, *c)
	if err != nil {
		t.Fatal(err)
	}
	if now, _ := e.store.Connection(ctx); now.SealedToken != c.SealedToken {
		t.Error("Reseal wrote to the store")
	}
	moved := *c
	moved.SealedToken = sealed
	_, _ = e.store.Connect(ctx, moved)
	if now, err := with("k2:" + keyB).Token(ctx); err != nil || now.Secret() != tok.Secret() {
		t.Fatalf("under the new key alone: %v", err)
	}

	other := *c
	other.ID = "another"
	if _, err := e.Reseal(ctx, other); !errors.Is(err, seal.ErrOpen) {
		t.Errorf("a token of another row: %v, want seal.ErrOpen", err)
	}
}
