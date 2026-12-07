package safefetch

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func blockedErr(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == CodeBlockedAddress
}

// Lifted from Deploybot's registry guard: the socket check refuses what the
// dial path should never have passed on.
func TestDialerControlRechecksAddress(t *testing.T) {
	g := &guard{}
	for _, addr := range []string{"127.0.0.1:443", "[::1]:443", "10.0.0.1:443", "[::ffff:169.254.169.254]:443", "100.64.0.1:443", "93.184.216.10:8443", "93.184.216.10:80"} {
		if err := g.control("tcp", addr, nil); !blockedErr(err) {
			t.Fatalf("%s: %v", addr, err)
		}
	}
	if err := g.control("tcp", "93.184.216.10:443", nil); err != nil {
		t.Fatalf("public: %v", err)
	}
	g.allowHTTP = true
	if err := g.control("tcp", "93.184.216.10:80", nil); err != nil {
		t.Fatalf("http allowed: %v", err)
	}
	if err := g.control("tcp", "127.0.0.1:80", nil); !blockedErr(err) {
		t.Fatalf("http allowed, loopback: %v", err)
	}
	g.allowPrivate = true
	if err := g.control("tcp", "127.0.0.1:8080", nil); err != nil {
		t.Fatalf("allow private: %v", err)
	}
}

// The production dialer against a real local listener, bypassing
// dialContext, so only the socket check can refuse it.
func TestRealDialerRefusesLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := (&guard{}).dialer().DialContext(ctx, "tcp", ln.Addr().String())
	if err == nil {
		conn.Close()
		t.Fatal("dialled loopback")
	}
	if !blockedErr(err) {
		t.Fatalf("err %v, want blocked_address", err)
	}
	conn, err = (&guard{allowPrivate: true}).dialer().DialContext(ctx, "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("allow private: %v", err)
	}
	conn.Close()
}

// The construction a product uses: no test hooks. A loopback server is
// refused by name and by literal before any connection.
func TestNewGuardsByDefault(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan struct{}, 1)
	go func() {
		if c, err := ln.Accept(); err == nil {
			c.Close()
			accepted <- struct{}{}
		}
	}()
	c := New(Options{Timeout: 2 * time.Second})
	for _, u := range []string{"https://127.0.0.1/", "https://localhost/", "https://[::1]/", "https://" + ln.Addr().String() + "/"} {
		_, err := c.Get(context.Background(), u)
		var e *Error
		if !errors.As(err, &e) || (e.Code != CodeBlockedAddress && e.Code != CodeInvalidURL) {
			t.Errorf("%s: %v", u, err)
		}
	}
	select {
	case <-accepted:
		t.Error("the loopback listener was reached")
	case <-time.After(100 * time.Millisecond):
	}
}

type fixedResolver []netip.Addr

func (r fixedResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return r, nil
}

// One timeout covers the lookup and every address tried: a host with many
// dead addresses holds the caller for one timeout, not one each.
func TestDialContextSharesOneTimeout(t *testing.T) {
	var dials atomic.Int32
	g := &guard{
		timeout:  100 * time.Millisecond,
		resolver: fixedResolver{netip.MustParseAddr("93.184.216.10"), netip.MustParseAddr("93.184.216.11"), netip.MustParseAddr("93.184.216.12"), netip.MustParseAddr("93.184.216.13")},
		dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			dials.Add(1)
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	start := time.Now()
	_, err := g.dialContext(context.Background(), "tcp", "slow.example.com:443")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want deadline exceeded", err)
	}
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Errorf("held for %v, want about one timeout", d)
	}
	if n := dials.Load(); n != 1 {
		t.Errorf("dialled %d addresses after the timeout, want 1", n)
	}
}
