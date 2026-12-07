package agent_test

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/turns"
	"github.com/more-than-code/product-kit/server/uistream"
)

// The product's pieces: its sign-in, its request body, its model and tools,
// and where it stores a turn.
var (
	registry = &turns.Registry{Store: turns.NewMemoryStore()} // a Postgres Store in production
	userOf   func(*http.Request) (string, bool)
	newModel func(body json.RawMessage) (agent.Model, error) // e.g. the server/llm Anthropic adapter
	tools    []agent.Tool
	store    func(user, turn string, chunks []any, out agent.Outcome)
)

// A chat route and its stop route, wired the way Briefed does it.
func Example() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/chat", func(w http.ResponseWriter, r *http.Request) {
		user, ok := userOf(r)
		if !ok {
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		var body struct {
			TurnID   string          `json:"turnId"`
			Messages json.RawMessage `json:"messages"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || !turns.IsTurnID(body.TurnID) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		m, err := newModel(body.Messages)
		if err != nil {
			http.Error(w, "chat unavailable", http.StatusServiceUnavailable)
			return
		}
		// Cut loose from the request: a client that leaves does not end the turn.
		ctx, done := registry.Start(context.WithoutCancel(r.Context()), user, body.TurnID)
		defer done()
		sw := uistream.New(w)
		out := agent.Run(ctx, m, tools, sw, agent.Options{})
		store(user, body.TurnID, sw.Chunks(), out)
	})
	mux.HandleFunc("POST /api/chat/turns/{turn}/stop", func(w http.ResponseWriter, r *http.Request) {
		user, ok := userOf(r)
		turn := r.PathValue("turn")
		if !ok || !turns.IsTurnID(turn) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if here, err := registry.Stop(r.Context(), user, turn); err != nil {
			log.Printf("chat stop: %v", err)
			if !here {
				http.Error(w, "stop failed", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
