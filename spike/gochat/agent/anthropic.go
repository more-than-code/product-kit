package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/more-than-code/product-kit/spike/gochat/uistream"
)

// Anthropic is a Model on the Claude Messages API: streamed, adaptive
// thinking with summarized display, effort, a cached system prompt, and the
// server web search tool beside the client tools.
type Anthropic struct {
	Client    anthropic.Client
	ModelID   string
	System    string
	Effort    anthropic.OutputConfigEffort
	MaxTokens int64
	// WebSearchMaxUses adds web search when above zero.
	WebSearchMaxUses int64

	history []anthropic.MessageParam
}

// AddUser appends a user message to the history.
func (a *Anthropic) AddUser(text string) {
	a.history = append(a.history, anthropic.NewUserMessage(anthropic.NewTextBlock(text)))
}

// AddAssistant appends an earlier assistant reply, as text.
func (a *Anthropic) AddAssistant(text string) {
	a.history = append(a.history, anthropic.NewAssistantMessage(anthropic.NewTextBlock(text)))
}

func (a *Anthropic) AddResults(results []Result) {
	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(results))
	for _, r := range results {
		blocks = append(blocks, anthropic.NewToolResultBlock(r.CallID, r.Output, r.IsError))
	}
	a.history = append(a.history, anthropic.NewUserMessage(blocks...))
}

func (a *Anthropic) params(tools []Tool) anthropic.MessageNewParams {
	adaptive := anthropic.ThinkingConfigAdaptiveParam{Display: anthropic.ThinkingConfigAdaptiveDisplaySummarized}
	p := anthropic.MessageNewParams{
		Model:     a.ModelID,
		MaxTokens: a.MaxTokens,
		Thinking:  anthropic.ThinkingConfigParamUnion{OfAdaptive: &adaptive},
		System: []anthropic.TextBlockParam{{
			Text:         a.System,
			CacheControl: anthropic.NewCacheControlEphemeralParam(),
		}},
		Messages: a.history,
		// Caches the conversation so far, so the next step and turn read it.
		CacheControl: anthropic.NewCacheControlEphemeralParam(),
	}
	if a.Effort != "" {
		p.OutputConfig = anthropic.OutputConfigParam{Effort: a.Effort}
	}
	for _, t := range tools {
		props, _ := t.Schema["properties"]
		req, _ := t.Schema["required"].([]string)
		tp := anthropic.ToolParam{
			Name:                t.Name,
			Description:         anthropic.String(t.Description),
			InputSchema:         anthropic.ToolInputSchemaParam{Properties: props, Required: req},
			EagerInputStreaming: anthropic.Bool(true),
		}
		p.Tools = append(p.Tools, anthropic.ToolUnionParam{OfTool: &tp})
	}
	if a.WebSearchMaxUses > 0 && len(tools) > 0 {
		p.Tools = append(p.Tools, anthropic.ToolUnionParam{OfWebSearchTool20260318: &anthropic.WebSearchTool20260318Param{
			MaxUses: anthropic.Int(a.WebSearchMaxUses),
		}})
	}
	return p
}

// open is a content block being streamed.
type open struct {
	kind   string // text, reasoning, tool, server-tool
	partID string
	callID string
	name   string
	input  []byte
}

func (a *Anthropic) Stream(ctx context.Context, step int, tools []Tool, w *uistream.Writer) (Step, error) {
	stream := a.Client.Messages.NewStreaming(ctx, a.params(tools))
	defer stream.Close()
	msg := anthropic.Message{}
	blocks := map[int64]*open{}
	var res Step
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return res, err
		}
		switch ev.Type {
		case "content_block_start":
			cb := ev.ContentBlock
			id := fmt.Sprintf("s%d-%d", step, ev.Index)
			switch cb.Type {
			case "text":
				blocks[ev.Index] = &open{kind: "text", partID: id}
				w.TextStart(id)
			case "thinking":
				blocks[ev.Index] = &open{kind: "reasoning", partID: id}
				w.ReasoningStart(id)
			case "tool_use":
				blocks[ev.Index] = &open{kind: "tool", callID: cb.ID, name: cb.Name}
				w.Chunk(uistream.ToolInputStart{Type: "tool-input-start", ToolCallID: cb.ID, ToolName: cb.Name})
			case "server_tool_use":
				blocks[ev.Index] = &open{kind: "server-tool", callID: cb.ID, name: cb.Name}
				w.Chunk(uistream.ToolInputStart{Type: "tool-input-start", ToolCallID: cb.ID, ToolName: cb.Name, ProviderExecuted: true})
			case "web_search_tool_result":
				var raw struct {
					Content json.RawMessage `json:"content"`
				}
				_ = json.Unmarshal([]byte(cb.RawJSON()), &raw)
				w.Chunk(uistream.ToolOutputAvailable{Type: "tool-output-available", ToolCallID: cb.ToolUseID, Output: webResults(raw.Content, w), ProviderExecuted: true})
			default:
				// Other server tool results (web search's code execution step,
				// web fetch): pass the content on so the tool part completes.
				if strings.HasSuffix(string(cb.Type), "_tool_result") && cb.ToolUseID != "" {
					var raw struct {
						Content json.RawMessage `json:"content"`
					}
					_ = json.Unmarshal([]byte(cb.RawJSON()), &raw)
					w.Chunk(uistream.ToolOutputAvailable{Type: "tool-output-available", ToolCallID: cb.ToolUseID, Output: raw.Content, ProviderExecuted: true})
				}
			}
		case "content_block_delta":
			b := blocks[ev.Index]
			if b == nil {
				continue
			}
			d := ev.Delta
			switch d.Type {
			case "text_delta":
				w.TextDelta(b.partID, d.Text)
			case "thinking_delta":
				w.ReasoningDelta(b.partID, d.Thinking)
			case "input_json_delta":
				b.input = append(b.input, d.PartialJSON...)
				if d.PartialJSON != "" {
					w.Chunk(uistream.ToolInputDelta{Type: "tool-input-delta", ToolCallID: b.callID, InputTextDelta: d.PartialJSON})
				}
			}
		case "content_block_stop":
			b := blocks[ev.Index]
			if b == nil {
				continue
			}
			delete(blocks, ev.Index)
			switch b.kind {
			case "text":
				w.TextEnd(b.partID)
			case "reasoning":
				w.ReasoningEnd(b.partID)
			case "tool", "server-tool":
				input := b.input
				if len(input) == 0 {
					input = []byte("{}")
				}
				avail := uistream.ToolInputAvailable{Type: "tool-input-available", ToolCallID: b.callID, ToolName: b.name, ProviderExecuted: b.kind == "server-tool"}
				if json.Valid(input) {
					avail.Input = json.RawMessage(input)
				} else {
					// Eager input streaming does not validate: a cut-off input
					// is reported, and runTool answers it as INVALID_JSON.
					q, _ := json.Marshal(string(input))
					avail.Input = q
				}
				w.Chunk(avail)
				if b.kind == "tool" {
					res.Calls = append(res.Calls, Call{ID: b.callID, Name: b.name, Input: input})
				}
			}
		}
	}
	err := stream.Err()
	u := msg.Usage
	res.Usage = Usage{
		InputTokens:      u.InputTokens,
		OutputTokens:     u.OutputTokens,
		CacheReadTokens:  u.CacheReadInputTokens,
		CacheWriteTokens: u.CacheCreationInputTokens,
		WebSearches:      u.ServerToolUse.WebSearchRequests,
	}
	if err != nil {
		return res, err
	}
	a.history = append(a.history, msg.ToParam())
	switch msg.StopReason {
	case anthropic.StopReasonToolUse:
		res.Finish = uistream.FinishToolCalls
		if len(res.Calls) == 0 {
			res.Continue = true
		}
	case anthropic.StopReasonPauseTurn:
		res.Continue = true
	case anthropic.StopReasonMaxTokens:
		res.Finish = uistream.FinishLength
		res.Calls = nil // a cut-off step runs no tools
	case anthropic.StopReasonRefusal:
		res.Finish = uistream.FinishOther
		res.Calls = nil
	default:
		res.Finish = uistream.FinishStop
	}
	return res, nil
}

// webResults turns a web search result block's content into the tool output
// and writes a source-url part for each result, as the TypeScript provider does.
func webResults(content json.RawMessage, w *uistream.Writer) any {
	var list []struct {
		Type  string `json:"type"`
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(content, &list); err != nil {
		// An error result is an object, not a list.
		return json.RawMessage(content)
	}
	out := make([]map[string]string, 0, len(list))
	for i, r := range list {
		out = append(out, map[string]string{"url": r.URL, "title": r.Title})
		w.Chunk(uistream.SourceURL{Type: "source-url", SourceID: fmt.Sprintf("%s-%d", r.URL, i), URL: r.URL, Title: r.Title})
	}
	return out
}
