package agent

import (
	"context"
	"fmt"

	"github.com/more-than-code/product-kit/spike/gochat/uistream"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/shared"
)

// OpenAI is a Model on OpenAI Chat Completions, the API Tutored uses (it
// stays on Chat Completions so an OpenAI-compatible provider can be dropped
// in). GPT-5.6 models need reasoning effort "none" with function tools there.
type OpenAI struct {
	Client  openai.Client
	ModelID string
	Effort  shared.ReasoningEffort

	history []openai.ChatCompletionMessageParamUnion
}

func (o *OpenAI) AddSystem(text string) { o.history = append(o.history, openai.SystemMessage(text)) }
func (o *OpenAI) AddUser(text string)   { o.history = append(o.history, openai.UserMessage(text)) }
func (o *OpenAI) AddAssistant(text string) {
	o.history = append(o.history, openai.AssistantMessage(text))
}

func (o *OpenAI) AddResults(results []Result) {
	for _, r := range results {
		o.history = append(o.history, openai.ToolMessage(r.Output, r.CallID))
	}
}

func (o *OpenAI) Stream(ctx context.Context, step int, tools []Tool, w *uistream.Writer) (Step, error) {
	p := openai.ChatCompletionNewParams{
		Model:         o.ModelID,
		Messages:      o.history,
		StreamOptions: openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)},
	}
	if o.Effort != "" {
		p.ReasoningEffort = o.Effort
	}
	for _, t := range tools {
		p.Tools = append(p.Tools, openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
			Name:        t.Name,
			Description: openai.String(t.Description),
			Parameters:  shared.FunctionParameters(t.Schema),
		}))
	}
	stream := o.Client.Chat.Completions.NewStreaming(ctx, p)
	defer stream.Close()
	acc := openai.ChatCompletionAccumulator{}
	textID := fmt.Sprintf("s%d-text", step)
	textOpen := false
	started := map[int64]string{} // tool call index -> id
	var res Step
	for stream.Next() {
		chunk := stream.Current()
		acc.AddChunk(chunk)
		if len(chunk.Choices) == 0 {
			continue
		}
		d := chunk.Choices[0].Delta
		if d.Content != "" {
			if !textOpen {
				w.TextStart(textID)
				textOpen = true
			}
			w.TextDelta(textID, d.Content)
		}
		for _, tc := range d.ToolCalls {
			if _, ok := started[tc.Index]; !ok && tc.ID != "" {
				started[tc.Index] = tc.ID
				w.Chunk(uistream.ToolInputStart{Type: "tool-input-start", ToolCallID: tc.ID, ToolName: tc.Function.Name})
			}
			if id := started[tc.Index]; id != "" && tc.Function.Arguments != "" {
				w.Chunk(uistream.ToolInputDelta{Type: "tool-input-delta", ToolCallID: id, InputTextDelta: tc.Function.Arguments})
			}
		}
	}
	if textOpen {
		w.TextEnd(textID)
	}
	err := stream.Err()
	res.Usage = Usage{
		InputTokens:     acc.Usage.PromptTokens,
		OutputTokens:    acc.Usage.CompletionTokens,
		CacheReadTokens: acc.Usage.PromptTokensDetails.CachedTokens,
		ReasoningTokens: acc.Usage.CompletionTokensDetails.ReasoningTokens,
	}
	if err != nil {
		return res, err
	}
	if len(acc.Choices) == 0 {
		return res, fmt.Errorf("openai: empty response")
	}
	choice := acc.Choices[0]
	o.history = append(o.history, choice.Message.ToParam())
	for _, tc := range choice.Message.ToolCalls {
		input := []byte(tc.Function.Arguments)
		if len(input) == 0 {
			input = []byte("{}")
		}
		avail := uistream.ToolInputAvailable{Type: "tool-input-available", ToolCallID: tc.ID, ToolName: tc.Function.Name, Input: input}
		if !jsonValid(input) {
			avail.Input = quoted(input)
		}
		w.Chunk(avail)
		res.Calls = append(res.Calls, Call{ID: tc.ID, Name: tc.Function.Name, Input: input})
	}
	switch choice.FinishReason {
	case "tool_calls":
		res.Finish = uistream.FinishToolCalls
	case "length":
		res.Finish = uistream.FinishLength
		res.Calls = nil
	case "content_filter":
		res.Finish = "content-filter"
		res.Calls = nil
	default:
		res.Finish = uistream.FinishStop
	}
	return res, nil
}
