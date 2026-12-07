package main

import (
	"errors"
	"os"

	"github.com/more-than-code/product-kit/spike/gochat/agent"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/shared"
)

// openAIModel is Tutored's setup: Chat Completions, gpt-5.6-luna, reasoning
// effort none (required with function tools on that endpoint).
func openAIModel(req chatRequest) (agent.Model, error) {
	if os.Getenv("OPENAI_API_KEY") == "" {
		return nil, errors.New("OPENAI_API_KEY is not set")
	}
	o := &agent.OpenAI{
		Client:  openai.NewClient(),
		ModelID: envOr("OPENAI_MODEL", "gpt-5.6-luna"),
		Effort:  shared.ReasoningEffortNone,
	}
	o.AddSystem(systemPrompt)
	for i, m := range req.Messages {
		if m.Role == "assistant" {
			o.AddAssistant(req.text(i))
		} else {
			o.AddUser(req.text(i))
		}
	}
	return o, nil
}
