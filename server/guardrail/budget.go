package guardrail

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/usage"
)

// Budget is one day's amount that all the chats it is given to (Config.Budget)
// share: a call in any of them counts against it, also while it runs. The amount
// can change while the server runs, such as from a settings page. Safe for
// concurrent use.
//
// The budget is this process's: what the calls cost is read from each chat's own
// Meter, so it outlasts a restart only when that Meter's Store does. The amount
// is not stored either: the product keeps its setting, and gives it to NewBudget
// when the server starts.
type Budget struct {
	mu      sync.Mutex
	day     int64
	chats   []*ledger
	held    int64 // for calls that run now
	lost    int64 // what could not be recorded today, as in ledger
	lostDay time.Time
}

// BudgetDay is a Budget as it stands, in micro-USD, for a settings page.
type BudgetDay struct {
	// Amount is what the chats may spend in a UTC day.
	Amount int64
	// Spent is what they have spent today.
	Spent int64
	// Least is the smallest amount with which every chat can answer: the
	// largest Spend.PerCall among them.
	Least int64
	// ResetsAt is when the next day starts.
	ResetsAt time.Time
}

// ErrBudgetTooSmall is Set's error for an amount under BudgetDay.Least.
var ErrBudgetTooSmall = errors.New("guardrail: a day's budget must be 0 or enough for one call of each chat")

var errBudgetNegative = errors.New("guardrail: a day's budget can't be under 0")

// NewBudget makes a budget of day micro-USD for a UTC day (price.ParseUSD reads
// an amount in dollars). With 0 the chats rest until Set gives them more. With an
// amount too small for a chat's dearest call that chat rests too, and New logs it.
func NewBudget(day int64) (*Budget, error) {
	if day < 0 {
		return nil, errBudgetNegative
	}
	return &Budget{day: day}, nil
}

// Set changes the amount, from the next model call on. 0 lets the chats rest. An
// amount below what is spent today ends the day at once.
func (b *Budget) Set(day int64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case day < 0:
		return errBudgetNegative
	case day > 0 && day < b.least():
		return ErrBudgetTooSmall
	}
	b.day = day
	return nil
}

// Today reads the amount and what is spent of it. Calls that still run are not
// in Spent.
func (b *Budget) Today(ctx context.Context) (BudgetDay, error) {
	b.mu.Lock()
	now := time.Now
	if len(b.chats) > 0 {
		now = b.chats[0].now
	}
	day := usage.Day(now())
	b.newDay(day.From)
	out := BudgetDay{Amount: b.day, Spent: b.lost, Least: b.least(), ResetsAt: day.ResetsAt}
	chats := slices.Clone(b.chats)
	b.mu.Unlock()
	spent, err := spentBy(ctx, chats, day.From)
	if err != nil {
		return BudgetDay{}, err
	}
	out.Spent += spent
	return out, nil
}

// join adds a chat. Its rows are found by its name, so a name can join once.
func (b *Budget) join(l *ledger) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if slices.ContainsFunc(b.chats, func(c *ledger) bool { return c.name == l.name }) {
		return fmt.Errorf("guardrail: two chats of one Budget have the name %q", l.name)
	}
	if b.day < l.caps.PerCall {
		l.log.Error("guardrail: the shared budget is too small for one call, so the chat rests", "chat", l.name)
	}
	b.chats = append(b.chats, l)
	return nil
}

// take holds one call's cost and refuses it when it does not fit. The caller
// gives it back in either case.
func (b *Budget) take(ctx context.Context, perCall int64, day usage.Period) error {
	b.mu.Lock()
	b.held += perCall
	b.newDay(day.From)
	amount, all, chats := b.day, b.held+b.lost, slices.Clone(b.chats)
	b.mu.Unlock()
	if amount < perCall { // Waiting does not help, so it says no time.
		return &Refused{Code: CodeSpend}
	}
	spent, err := spentBy(ctx, chats, day.From) // After what is held, as in ledger.hold.
	if err != nil {
		return err
	}
	if spent+all > amount {
		return &Refused{Code: CodeSpend, ResetsAt: day.ResetsAt}
	}
	return nil
}

func (b *Budget) give(perCall int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.held -= perCall
}

func (b *Budget) lose(cost int64, day time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.newDay(day)
	b.lost += cost
}

// newDay and least need b.mu.
func (b *Budget) newDay(day time.Time) {
	if !b.lostDay.Equal(day) {
		b.lostDay, b.lost = day, 0
	}
}

func (b *Budget) least() (most int64) {
	for _, c := range b.chats {
		most = max(most, c.caps.PerCall)
	}
	return most
}

func spentBy(ctx context.Context, chats []*ledger, since time.Time) (total int64, err error) {
	for _, c := range chats {
		spent, err := c.meter.Store.GroupSpentSince(ctx, c.name, since)
		if err != nil {
			return 0, err
		}
		total += spent
	}
	return total, nil
}
