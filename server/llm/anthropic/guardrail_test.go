package anthropic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/guardrail"
)

func TestTurnModelSendsWhatPassedTheChecks(t *testing.T) {
	p := &provider{files: []string{"answer", "refusal"}}
	client := newModel(t, p).Client
	prepare := TurnModel(client, "claude-haiku-5-5", "I can only help with Example.")
	passed := guardrail.Prepared{
		System: "You answer questions about Example.", Text: "And a port?", MaxTokens: 600,
		History: []guardrail.Message{{Role: guardrail.RoleUser, Text: "What is a host?"}, {Role: guardrail.RoleAssistant, Text: "A server."}},
	}
	var bodies []string
	for range 2 {
		m, err := prepare(t.Context(), passed)
		if err != nil {
			t.Fatal(err)
		}
		out, stream := turn(t, m.(*Model), nil, agent.Options{})
		if out.Err != nil {
			t.Fatal(out.Err)
		}
		bodies = append(bodies, stream)
	}
	sent := jsonOf(p.bodies[0])
	at := 0
	for _, part := range []string{`"max_tokens":600`, "What is a host?", `"role":"user"`, "A server.", `"role":"assistant"`, "And a port?", `"role":"user"`} {
		next := strings.Index(sent[at:], part)
		if next < 0 {
			t.Fatalf("no %s after byte %d of %s", part, at, sent)
		}
		at += next
	}
	if !strings.Contains(sent, `"effort":"low"`) || !strings.Contains(sent, passed.System) {
		t.Error(sent)
	}
	if !strings.Contains(bodies[1], "I can only help with Example.") {
		t.Errorf("a question that Claude declines: %s", bodies[1])
	}
}

func TestTopicCheck(t *testing.T) {
	p := &provider{files: []string{"answer"}}
	check := TopicCheck(newModel(t, p).Client, "claude-haiku-5-5")
	q := guardrail.Question{System: "Judge it.", Text: "the message", MaxTokens: 1024}
	a, err := check(t.Context(), q)
	if err != nil || !strings.HasPrefix(a.Text, "The sum is 42.") || a.Model != "claude-haiku-5-5" || a.Usage != (agent.Usage{InputTokens: 498, OutputTokens: 41}) || a.Refused || a.CutOff {
		t.Fatalf("%+v %v", a, err)
	}
	sent := jsonOf(p.bodies[0])
	for _, part := range []string{"Judge it.", "the message", `"max_tokens":1024`} {
		if !strings.Contains(sent, part) {
			t.Errorf("no %s in %s", part, sent)
		}
	}
	if _, tools := p.bodies[0]["tools"]; tools {
		t.Error("the check has tools")
	}

	// The provider has no more recordings and answers 400. A failed call still
	// has a model, so its cost can be told.
	a, err = check(t.Context(), q)
	if err == nil || a.Model != "claude-haiku-5-5" {
		t.Fatalf("%+v %v", a, err)
	}
	if got := ErrorStatus(fmt.Errorf("wrapped: %w", err)); got != http.StatusBadRequest {
		t.Errorf("status %d", got)
	}
	if ErrorStatus(context.DeadlineExceeded) != 0 || ErrorStatus(errors.New("private")) != 0 || ErrorStatus(nil) != 0 {
		t.Error("a status from an error that has none")
	}
}
