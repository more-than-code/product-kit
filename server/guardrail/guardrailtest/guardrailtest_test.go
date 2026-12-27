package guardrailtest

import (
	"context"
	"errors"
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
	g, err := guardrail.New(guardrail.Config{Rules: rules, Counts: p.Counts, Meter: p.Meter, Ask: p.Ask, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	return route(func(w http.ResponseWriter, r *http.Request) {
		_, err := g.Run(context.WithoutCancel(r.Context()), guardrail.Turn{
			Person: "session-1", Conversation: "chat-1", Started: started, Text: r.FormValue("text"),
			Tools: p.Tools, Model: p.Model, Open: func() *uistream.Writer { return uistream.New(w) },
		})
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
	Run(t, Harness{Rules: rules, Chat: guarded})
}

func TestEveryCheckFailsWithoutTheGuardrail(t *testing.T) {
	all := checks(rules)
	if len(all) != 7 {
		t.Fatalf("%d checks", len(all))
	}
	for _, c := range all {
		if err := c.run(t, Harness{Rules: rules, Chat: bare}); err == nil {
			t.Errorf("%q passes on a chat without the guardrail", c.name)
		}
	}
}
