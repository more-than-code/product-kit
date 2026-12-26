package account

import (
	"context"
	"log/slog"
)

// The forms a check that a person is there can be for: what the page gives the
// check as its action (the web HumanCheck), and what Config.HumanCheck is asked.
const (
	// HumanSignUp is for a registration, and for sending its link again.
	HumanSignUp = "sign-up"
	// HumanReset is for a password reset.
	HumanReset = "reset"
)

type humanTokenKey struct{}

// WithHumanToken puts the token of a passed check on the context for Register,
// RegisterWithoutPassword, RegisterLater, ResendVerification and Forgot. The
// product passes what the page sent, unchecked; "" is as no token.
func WithHumanToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, humanTokenKey{}, token)
}

// admitCaller takes a mail form's limits for the caller's network, own, and with
// Config.HumanCheck asks for the check on a busy day. It runs before the address is
// looked up, so what it answers says nothing about an account.
//
// A request without a token takes a place among the day's unchecked ones, of its
// network and then of everyone, or is refused. That comes before own, so a person
// who is asked for the check has not used up a try. A request with a token takes
// its try first: a robot cannot make the product ask the provider without end.
func (s *Service) admitCaller(ctx context.Context, action string, unchecked, uncheckedIP Rule, ip string, own ...Rule) error {
	tok, _ := ctx.Value(humanTokenKey{}).(string)
	if s.c.HumanCheck != nil && tok == "" {
		err := s.c.Limiter.IP(ctx, uncheckedIP, ip)
		if err == nil {
			err = s.c.Limiter.all(ctx, unchecked)
		}
		if limited(err) {
			return ErrHumanCheckNeeded
		}
		if err != nil {
			return err
		}
	}
	for _, r := range own {
		if err := s.c.Limiter.IP(ctx, r, ip); err != nil {
			return err
		}
	}
	if s.c.HumanCheck == nil || tok == "" {
		return nil
	}
	passed, err := s.c.HumanCheck.Check(ctx, action, tok)
	switch {
	case err != nil:
		slog.Default().WarnContext(ctx, "account: could not check that a person is there, the request is refused", "action", action, "error", err)
		return ErrHumanCheckUnavailable
	case !passed:
		return ErrHumanCheckFailed
	}
	return nil
}
