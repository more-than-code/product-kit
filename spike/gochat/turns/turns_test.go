package turns

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errStop = errors.New("stop")

func TestStopRunningTurn(t *testing.T) {
	m := NewMemory()
	ctx, _ := m.Start(context.Background(), "u1", "A0000000-0000-0000-0000-000000000000")
	if m.Stop("u2", "a0000000-0000-0000-0000-000000000000", errStop) {
		t.Fatal("another user's stop reached the turn")
	}
	if !m.Stop("u1", "a0000000-0000-0000-0000-000000000000", errStop) {
		t.Fatal("stop missed")
	}
	if !errors.Is(context.Cause(ctx), errStop) {
		t.Fatalf("cause = %v", context.Cause(ctx))
	}
}

func TestEarlyStopApplies(t *testing.T) {
	m := NewMemory()
	if m.Stop("u", "t", errStop) {
		t.Fatal("stopped a turn that is not running")
	}
	ctx, _ := m.Start(context.Background(), "u", "t")
	if !errors.Is(context.Cause(ctx), errStop) {
		t.Fatal("early stop not applied")
	}
}

func TestEarlyStopExpires(t *testing.T) {
	m := NewMemory()
	now := time.Now()
	m.now = func() time.Time { return now }
	m.Stop("u", "t", errStop)
	now = now.Add(EarlyStop + time.Second)
	ctx, _ := m.Start(context.Background(), "u", "t")
	if ctx.Err() != nil {
		t.Fatal("expired early stop applied")
	}
}

func TestIsTurnID(t *testing.T) {
	if !IsTurnID("0d4b3a7e-1c2f-4e5a-9b8c-7d6e5f4a3b2c") || IsTurnID("../x") {
		t.Fatal("IsTurnID")
	}
}
