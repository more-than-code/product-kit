package signup_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/signup"
)

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		mode    signup.Mode
		perDay  int
		invited bool
		today   int
		want    error
	}{
		{signup.Invited, 0, false, 0, signup.ErrInviteOnly},
		{signup.Invited, 0, true, 0, nil},
		{signup.Invited, 5, true, 9, nil}, // the cap is the open mode's
		{signup.Open, 0, false, 1000, nil},
		{signup.Open, 5, false, 4, nil},
		{signup.Open, 5, false, 5, signup.ErrFull},
		{signup.Open, 5, false, 6, signup.ErrFull},
		{signup.Open, 5, true, 5, signup.ErrFull}, // an invitation adds no place
		{signup.Closed, 0, false, 0, signup.ErrClosed},
		{signup.Closed, 0, true, 0, signup.ErrClosed},
	} {
		f := signup.Facts{Rule: signup.Rule{Mode: c.mode, PerDay: c.perDay}, Invited: c.invited, Today: c.today}
		if err := f.Check(); !errors.Is(err, c.want) {
			t.Errorf("%+v: %v, want %v", f, err, c.want)
		}
	}
	// A rule that means nothing lets nobody in, and is not a refusal to show.
	for _, r := range []signup.Rule{{}, {Mode: "Open"}, {Mode: signup.Open, PerDay: -1}} {
		err := signup.Facts{Rule: r, Invited: true}.Check()
		if _, _, ok := signup.Status(err); err == nil || ok || r.Validate() == nil {
			t.Errorf("rule %+v: %v", r, err)
		}
	}
}

func TestDay(t *testing.T) {
	auckland := time.FixedZone("NZDT", 13*3600)
	if got := signup.Day(time.Date(2026, 12, 24, 12, 59, 0, 0, auckland)); !got.Equal(time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Day = %v", got)
	}
	if got := signup.Day(time.Date(2026, 12, 24, 13, 0, 0, 0, auckland)); !got.Equal(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Day = %v", got)
	}
}

func TestStatus(t *testing.T) {
	for err, want := range map[error]string{
		signup.ErrInviteOnly: "signup_invite_only", signup.ErrClosed: "signup_closed", signup.ErrFull: "signup_full",
	} {
		if status, code, ok := signup.Status(fmt.Errorf("x: %w", err)); status != 403 || code != want || !ok {
			t.Errorf("Status(%v) = %d %q %v", err, status, code, ok)
		}
	}
	if _, _, ok := signup.Status(errors.New("down")); ok {
		t.Error("any error is a refusal")
	}
}
