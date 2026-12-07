package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	aoption "github.com/anthropics/anthropic-sdk-go/v2/option"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/more-than-code/product-kit/spike/gochat/agent"
	"github.com/more-than-code/product-kit/spike/gochat/turns"
	"github.com/more-than-code/product-kit/spike/gochat/uistream"
)

// instance names this process, so a stop's answer shows which instance it reached.
var instance = func() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}()

var registry turns.Registry = turns.NewMemory()

const systemPrompt = "You are a test assistant for a streaming spike. Answer briefly. " +
	"Use the add tool for arithmetic and the wait tool only when asked to wait."

// chatRequest is the part of Briefed's and Tutored's chat body the spike reads.
type chatRequest struct {
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
		Parts   []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"parts"`
	} `json:"messages"`
	TurnID   string `json:"turnId"`
	Provider string `json:"provider"`
	Effort   string `json:"effort"`
	// FakeWords makes the fake provider write that many words, 4 a second (3400 runs past the 780 s turn deadline).
	FakeWords int `json:"fakeWords"`
}

func (m chatRequest) text(i int) string {
	msg := m.Messages[i]
	if msg.Content != "" {
		return msg.Content
	}
	var b strings.Builder
	for _, p := range msg.Parts {
		if p.Type == "text" {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

func turnDeadline() time.Duration {
	if s, err := strconv.Atoi(os.Getenv("TURN_DEADLINE_SECONDS")); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 780 * time.Second
}

func model(req chatRequest) (agent.Model, error) {
	switch req.Provider {
	case "fake":
		words := min(max(req.FakeWords, 1), 3400)
		return &agent.Fake{Words: words, Every: 250 * time.Millisecond, CallAdd: true}, nil
	case "", "anthropic":
		key := envOr("KIT_ANTHROPIC_API_KEY", os.Getenv("ANTHROPIC_API_KEY"))
		if key == "" {
			return nil, errors.New("KIT_ANTHROPIC_API_KEY is not set")
		}
		a := &agent.Anthropic{
			Client:           anthropic.NewClient(aoption.WithAPIKey(key)),
			ModelID:          envOr("ANTHROPIC_MODEL", "claude-haiku-5-5"),
			System:           systemPrompt,
			Effort:           anthropic.OutputConfigEffort(effortOr(req.Effort, "low")),
			MaxTokens:        16000,
			WebSearchMaxUses: 2,
		}
		for i, m := range req.Messages {
			if m.Role == "assistant" {
				a.AddAssistant(req.text(i))
			} else {
				a.AddUser(req.text(i))
			}
		}
		return a, nil
	case "openai":
		return openAIModel(req)
	}
	return nil, errors.New("unknown provider")
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func effortOr(e, def string) string {
	switch e {
	case "low", "medium", "high":
		return e
	}
	return def
}

func chat(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || len(req.Messages) == 0 {
		http.Error(w, `{"error":"invalid chat request"}`, http.StatusBadRequest)
		return
	}
	m, err := model(req)
	if err != nil {
		log.Printf("chat: %v", err)
		http.Error(w, `{"error":"chat unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	// The turn does not end when the client goes away: its context is cut
	// loose from the request's. Only Stop and the deadline end it early.
	ctx := context.WithoutCancel(r.Context())
	user := "anon" // the spike has no sign-in; Vercel deployment protection guards it
	turnID := ""
	if turns.IsTurnID(req.TurnID) {
		turnID = req.TurnID
		var cancel context.CancelCauseFunc
		ctx, cancel = registry.Start(ctx, user, turnID)
		defer cancel(nil)
		defer registry.Finish(user, turnID)
	}
	w.Header().Set("X-Spike-Instance", instance) // lets the stop measurement match a turn to its instance
	sw := uistream.New(w)
	out := agent.Run(ctx, m, agent.ToyTools(), sw, agent.Options{MaxSteps: 6, Deadline: turnDeadline()})
	save(turnID, req.Provider, sw, out)
}

// save stands in for storing the turn: one log line with what would be stored.
func save(turnID, provider string, sw *uistream.Writer, out agent.Outcome) {
	var text, reasoning, tools int
	for _, c := range sw.Chunks() {
		switch v := c.(type) {
		case uistream.Delta:
			if v.Type == "text-delta" {
				text += len(v.Delta)
			} else {
				reasoning += len(v.Delta)
			}
		case uistream.ToolInputAvailable:
			tools++
		}
	}
	line, _ := json.Marshal(map[string]any{
		"event": "turn.saved", "instance": instance, "turn": turnID, "provider": provider,
		"end": out.End, "finish": out.Finish, "steps": out.Steps, "usage": out.Usage,
		"text_chars": text, "reasoning_chars": reasoning, "tool_calls": tools,
		"client_gone": sw.Err() != nil, "duration_ms": out.Duration.Milliseconds(),
		"error": errString(out.Err),
	})
	log.Print(string(line))
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	// A short line: provider errors can be long; never the request or a key.
	s := err.Error()
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// stop is Briefed's POST /api/chat/turns/{turn}/stop.
func stop(w http.ResponseWriter, r *http.Request) {
	turn := r.PathValue("turn")
	if !turns.IsTurnID(turn) {
		http.Error(w, `{"error":"invalid turn"}`, http.StatusBadRequest)
		return
	}
	stopped := registry.Stop("anon", turn, agent.ErrStopped)
	log.Printf(`{"event":"chat.stop","instance":%q,"turn":%q,"stopped":%t}`, instance, turn, stopped)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"stopped": stopped, "instance": instance})
}
