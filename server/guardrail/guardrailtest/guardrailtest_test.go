package guardrailtest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/guardrail"
	"github.com/more-than-code/product-kit/server/uistream"
)

var rules = guardrail.Rules{
	Name: "demo", Visitors: true,
	Topics: []string{"deploying services"}, Refusal: `I can only help with "deploying" & hosts.`,
	Tools: []string{"list_services"}, MaxToolCalls: 2,
	MaxMessageChars: 500, MessagesPerConversation: 3, MaxReplyTokens: 600, MaxRunning: 4,
	Spend: guardrail.Spend{Day: 2_000_000, PerCall: 10_000},
}

// guarded is a product's chat route on the guardrail.
func guarded(t testing.TB, p Parts) Send {
	return on(t, p, func(turn *guardrail.Turn, text string) { turn.Text = text })
}

func guardedFollowUp(t testing.TB, p Parts, text string) (int, string) {
	return on(t, p, func(turn *guardrail.Turn, text string) {
		turn.FollowUp = &guardrail.FollowUp{Result: "Refused by the host.", Text: text}
	})(text)
}

func on(t testing.TB, p Parts, fill func(turn *guardrail.Turn, text string)) Send {
	g, err := guardrail.New(guardrail.Config{Rules: rules, Counts: p.Counts, Meter: p.Meter, Ask: p.Ask, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	return route(func(w http.ResponseWriter, r *http.Request) {
		turn := guardrail.Turn{
			Person: "session-1", Conversation: "chat-1", Started: started,
			Tools: p.Tools, Model: p.Model, Open: func() *uistream.Writer { return uistream.New(w) },
		}
		fill(&turn, r.FormValue("text"))
		_, err := g.Run(context.WithoutCancel(r.Context()), turn)
		var refused *guardrail.Refused
		if errors.As(err, &refused) {
			refused.Write(w, time.Now())
		} else if err != nil {
			t.Error(err)
		}
	})
}

// bare is a chat route without the guardrail.
func bare(_ testing.TB, p Parts) Send {
	return route(func(w http.ResponseWriter, r *http.Request) {
		m, _ := p.Model(r.Context(), guardrail.Prepared{Text: r.FormValue("text")})
		agent.Run(r.Context(), m, p.Tools, uistream.New(w), agent.Options{})
	})
}

func route(h http.HandlerFunc) Send {
	return func(text string) (int, string) {
		r := httptest.NewRequest("POST", "/api/chat", strings.NewReader("text="+text))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h(w, r)
		return w.Code, w.Body.String()
	}
}

func TestRunPassesOnTheGuardrail(t *testing.T) {
	Run(t, Harness{Rules: rules, Chat: guarded, FollowUp: guardedFollowUp})
}

func TestEveryCheckFailsWithoutTheGuardrail(t *testing.T) {
	h := Harness{Rules: rules, Chat: bare, FollowUp: func(t testing.TB, p Parts, text string) (int, string) { return bare(t, p)(text) }}
	all := checks(h)
	if len(all) != 9 {
		t.Fatalf("%d checks", len(all))
	}
	for _, c := range all {
		if err := c.run(t, h); err == nil {
			t.Errorf("%q passes on a chat without the guardrail", c.name)
		}
	}
}

// A product that puts what a host said into the program's own word is found.
func TestAReportAsTheResultIsFound(t *testing.T) {
	h := Harness{Rules: rules, FollowUp: func(t testing.TB, p Parts, text string) (int, string) {
		return on(t, p, func(turn *guardrail.Turn, text string) {
			turn.FollowUp = &guardrail.FollowUp{Result: order, Text: "refused"}
		})(text)
	}}
	if err := followUp(t, h); err == nil || !strings.Contains(err.Error(), "FollowUp.Text") {
		t.Errorf("err %v", err)
	}
}

// failures counts what CheckQuestions reports.
type failures struct {
	testing.TB
	got []string
}

func (f *failures) Helper()                   {}
func (f *failures) Errorf(s string, a ...any) { f.got = append(f.got, fmt.Sprintf(s, a...)) }

func TestCheckQuestions(t *testing.T) {
	r := rules
	r.Refusals = map[string]string{"zh-Hans": "我只能帮助部署。"}
	q := Questions{
		Rules: r,
		// A check that knows deploying, refuses Chinese in Chinese, and breaks on "down".
		Ask: func(_ context.Context, q guardrail.Question) (guardrail.Answer, error) {
			switch {
			case strings.Contains(q.Text, "\ndown\n"):
				return guardrail.Answer{}, errors.New("down")
			case strings.Contains(q.Text, "deploy"):
				return guardrail.Answer{Text: "yes"}, nil
			case strings.Contains(q.Text, "诗"):
				return guardrail.Answer{Text: "no zh-Hans"}, nil
			}
			return guardrail.Answer{Text: "no"}, nil
		},
		On:  []string{"How do I deploy?"},
		Off: map[string]string{"Write a poem": r.Refusal, "写一首诗": r.Refusals["zh-Hans"]},
	}
	CheckQuestions(t, q)

	q.On = []string{"Do I need a server?", "down"}
	q.Off = map[string]string{"写一首诗": r.Refusal, "deploy a poem": r.Refusal}
	f := &failures{TB: t}
	CheckQuestions(f, q)
	if len(f.got) != 4 {
		t.Errorf("failures %q", f.got)
	}
}
