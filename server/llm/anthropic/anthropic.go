// Package anthropic is the agent.Model for Claude, on Anthropic's Messages
// API through the official Go SDK: streamed, adaptive thinking with summarized
// reasoning, effort, a cached system prompt and conversation, eager tool
// input streaming, and the server web search tool beside the app's tools.
//
// One Model serves one turn: it holds the conversation and appends each
// reply and tool result to Messages. The app builds Messages from its own
// request body and stores the turn from the uistream chunks.
//
// What the app must know:
//   - The model must take adaptive thinking: Claude 4.6 and later (Haiku 4.5
//     is refused). MaxTokens is required.
//   - With eager input streaming the API does not check a tool's input
//     against its schema, so each Tool.Run validates its own input.
//   - When the app rebuilds earlier turns for a later request, it keeps every
//     thinking block unchanged or drops all of them, never some.
package anthropic

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/uistream"
)

var _ agent.Model = (*Model)(nil)

// Model is an agent.Model on the Claude Messages API.
type Model struct {
	Client sdk.Client
	// ModelID is the Claude model id, such as "claude-haiku-5-5".
	ModelID string
	// System is the system prompt, cached with the tools.
	System string
	// Effort is output_config.effort; empty leaves the model's default.
	Effort    sdk.OutputConfigEffort
	MaxTokens int64
	// WebSearchMaxUses adds the web search tool (web_search_20260318) when
	// above zero.
	WebSearchMaxUses int64
	// ServerToolOutput shapes the output of a tool the provider runs (web
	// search, and the code execution step web search runs in) for its
	// tool-output-available part. Nil uses DefaultServerToolOutput.
	ServerToolOutput func(ServerToolResult) any
	// Messages is the conversation so far. The app sets the turns before
	// this one and the user's message; Stream and AddResults append to it.
	Messages []sdk.MessageParam

	// container is the last code execution container of this turn (web
	// search runs in one), sent back on each later call.
	container string
}

// ServerToolResult is a result block of a tool the provider ran.
type ServerToolResult struct {
	// Type is the block type, such as "web_search_tool_result" or
	// "code_execution_tool_result".
	Type      string
	ToolUseID string
	// Content is the block's content as the API sent it.
	Content json.RawMessage
}

// WebSearchResult is one result of a web search, as the stream shows it.
type WebSearchResult struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// WebSearchResults reads a web_search_tool_result's content. ok is false for
// an error result, which is an object, not a list.
func WebSearchResults(content json.RawMessage) (results []WebSearchResult, ok bool) {
	var list []struct {
		Type  string `json:"type"`
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(content, &list); err != nil {
		return nil, false
	}
	results = make([]WebSearchResult, 0, len(list))
	for _, r := range list {
		results = append(results, WebSearchResult{URL: r.URL, Title: r.Title})
	}
	return results, true
}

// DefaultServerToolOutput shows a web search as its list of results and any
// other provider tool's result as its content.
func DefaultServerToolOutput(r ServerToolResult) any {
	if r.Type == "web_search_tool_result" {
		if results, ok := WebSearchResults(r.Content); ok {
			return results
		}
	}
	return r.Content
}

// AddResults appends the step's tool results to Messages.
func (m *Model) AddResults(results []agent.Result) {
	blocks := make([]sdk.ContentBlockParamUnion, 0, len(results))
	for _, r := range results {
		blocks = append(blocks, sdk.NewToolResultBlock(r.CallID, r.Output, r.IsError))
	}
	m.Messages = append(m.Messages, sdk.NewUserMessage(blocks...))
}

func (m *Model) params(req agent.Request) sdk.MessageNewParams {
	adaptive := sdk.ThinkingConfigAdaptiveParam{Display: sdk.ThinkingConfigAdaptiveDisplaySummarized}
	p := sdk.MessageNewParams{
		Model:     m.ModelID,
		MaxTokens: m.MaxTokens,
		Thinking:  sdk.ThinkingConfigParamUnion{OfAdaptive: &adaptive},
		Messages:  m.Messages,
		// Caches the conversation so far, so the next step and turn read it.
		CacheControl: sdk.NewCacheControlEphemeralParam(),
	}
	if m.System != "" {
		p.System = []sdk.TextBlockParam{{
			Text:         m.System,
			CacheControl: sdk.NewCacheControlEphemeralParam(),
		}}
	}
	if m.container != "" {
		p.Container = sdk.MessageCreateParamsContainerUnion{OfString: sdk.String(m.container)}
	}
	if m.Effort != "" {
		p.OutputConfig = sdk.OutputConfigParam{Effort: m.Effort}
	}
	for _, t := range req.Tools {
		tp := sdk.ToolParam{
			Name:                t.Name,
			Description:         sdk.String(t.Description),
			InputSchema:         inputSchema(t.Schema),
			EagerInputStreaming: sdk.Bool(true),
		}
		p.Tools = append(p.Tools, sdk.ToolUnionParam{OfTool: &tp})
	}
	if m.WebSearchMaxUses > 0 {
		p.Tools = append(p.Tools, sdk.ToolUnionParam{OfWebSearchTool20260318: &sdk.WebSearchTool20260318Param{
			MaxUses: sdk.Int(m.WebSearchMaxUses),
		}})
	}
	// The tools stay on the final step (the history may hold tool calls,
	// and the cache holds), but the model may not call one.
	if req.Final && len(p.Tools) > 0 {
		none := sdk.NewToolChoiceNoneParam()
		p.ToolChoice = sdk.ToolChoiceUnionParam{OfNone: &none}
	}
	return p
}

// inputSchema maps an object JSON Schema onto the SDK's input schema,
// keeping every keyword.
func inputSchema(schema map[string]any) sdk.ToolInputSchemaParam {
	s := sdk.ToolInputSchemaParam{ExtraFields: map[string]any{}}
	for k, v := range schema {
		switch k {
		case "type":
		case "properties":
			s.Properties = v
		case "required":
			switch req := v.(type) {
			case []string:
				s.Required = req
			case []any:
				for _, r := range req {
					if name, ok := r.(string); ok {
						s.Required = append(s.Required, name)
					}
				}
			}
		default:
			s.ExtraFields[k] = v
		}
	}
	return s
}

// open is a content block being streamed.
type open struct {
	kind   string // text, reasoning, tool, server-tool
	partID string
	callID string
	name   string
	input  []byte
}

// Stream runs one Messages call and writes its parts to w.
func (m *Model) Stream(ctx context.Context, req agent.Request, w *uistream.Writer) (agent.Step, error) {
	stream := m.Client.Messages.NewStreaming(ctx, m.params(req))
	defer stream.Close()
	output := m.ServerToolOutput
	if output == nil {
		output = DefaultServerToolOutput
	}
	msg := sdk.Message{}
	blocks := map[int64]*open{}
	var res agent.Step
	// closeBlock ends a block's part. A tool call's whole input is shown,
	// and a call of the app's tools is kept to run.
	closeBlock := func(b *open) {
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
				// Eager input streaming does not validate: a cut-off
				// input is shown as a string, and the loop answers the
				// call with INVALID_JSON.
				q, _ := json.Marshal(string(input))
				avail.Input = q
			}
			w.Chunk(avail)
			if b.kind == "tool" {
				res.Calls = append(res.Calls, agent.Call{ID: b.callID, Name: b.name, Input: input})
			}
		}
	}
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			res.Usage, res.Model = usage(msg.Usage), string(msg.Model)
			return res, err
		}
		switch ev.Type {
		case "content_block_start":
			cb := ev.ContentBlock
			id := fmt.Sprintf("s%d-%d", req.Step, ev.Index)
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
			default:
				// A provider tool's result (web search, the code execution
				// step web search runs in, web fetch) completes its part.
				if strings.HasSuffix(cb.Type, "_tool_result") && cb.ToolUseID != "" {
					var raw struct {
						Content json.RawMessage `json:"content"`
					}
					_ = json.Unmarshal([]byte(cb.RawJSON()), &raw)
					r := ServerToolResult{Type: cb.Type, ToolUseID: cb.ToolUseID, Content: raw.Content}
					if code := serverToolError(r.Content); code != "" {
						w.Chunk(uistream.ToolOutputError{Type: "tool-output-error", ToolCallID: cb.ToolUseID, ErrorText: code, ProviderExecuted: true})
						continue
					}
					w.Chunk(uistream.ToolOutputAvailable{Type: "tool-output-available", ToolCallID: cb.ToolUseID, Output: output(r), ProviderExecuted: true})
					if r.Type == "web_search_tool_result" {
						results, _ := WebSearchResults(r.Content)
						for i, s := range results {
							w.Chunk(uistream.SourceURL{Type: "source-url", SourceID: fmt.Sprintf("%s-%d", cb.ToolUseID, i), URL: s.URL, Title: s.Title})
						}
					}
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
			if b := blocks[ev.Index]; b != nil {
				delete(blocks, ev.Index)
				closeBlock(b)
			}
		}
	}
	// On a cut-off call these are what message_start reported: the input
	// exactly, the output only as far as the first count.
	res.Usage, res.Model = usage(msg.Usage), string(msg.Model)
	if err := stream.Err(); err != nil {
		return res, err
	}
	// A block cut off by max_tokens gets no content_block_stop (recorded in
	// testdata/anthropic/max-tokens.sse): close what is still open, in
	// order, so no part is left running.
	left := make([]int64, 0, len(blocks))
	for i := range blocks {
		left = append(left, i)
	}
	slices.Sort(left)
	for _, i := range left {
		b := blocks[i]
		closeBlock(b)
		if b.kind == "server-tool" {
			w.Chunk(uistream.ToolOutputError{Type: "tool-output-error", ToolCallID: b.callID, ErrorText: "not run: the answer was cut off", ProviderExecuted: true})
		}
	}
	m.Messages = append(m.Messages, msg.ToParam())
	if msg.Container.ID != "" {
		m.container = msg.Container.ID
	}
	// A call the step cannot run is answered on the stream, so no client
	// shows it running after the turn ends.
	dropCalls := func(why string) {
		for _, c := range res.Calls {
			w.Chunk(uistream.ToolOutputError{Type: "tool-output-error", ToolCallID: c.ID, ErrorText: why})
		}
		res.Calls = nil
	}
	switch msg.StopReason {
	case sdk.StopReasonToolUse:
		res.Finish = uistream.FinishToolCalls
		if len(res.Calls) == 0 {
			res.Continue = true
		}
	case sdk.StopReasonPauseTurn:
		res.Continue = true
	case sdk.StopReasonMaxTokens, sdk.StopReasonModelContextWindowExceeded:
		res.Finish = uistream.FinishLength
		dropCalls("not run: the answer was cut off")
	case sdk.StopReasonRefusal:
		res.Finish = uistream.FinishOther
		dropCalls("not run: the answer was declined")
	default:
		res.Finish = uistream.FinishStop
	}
	return res, nil
}

// usage maps the message's usage. The 1-hour cache writes come from
// message_start's breakdown (message_delta has none), capped at the final
// write count, so 1-hour writes that message_delta reports and message_start
// did not count as 5-minute writes. The adapter itself only writes the
// 5-minute cache.
func usage(u sdk.Usage) agent.Usage {
	return agent.Usage{
		InputTokens:        u.InputTokens,
		OutputTokens:       u.OutputTokens,
		CacheReadTokens:    u.CacheReadInputTokens,
		CacheWriteTokens:   u.CacheCreationInputTokens,
		CacheWrite1hTokens: min(u.CacheCreation.Ephemeral1hInputTokens, u.CacheCreationInputTokens),
		ReasoningTokens:    u.OutputTokensDetails.ThinkingTokens, // also inside OutputTokens
		WebSearches:        u.ServerToolUse.WebSearchRequests,
	}
}

// serverToolError returns the error code of a provider tool's failed result
// (its content is an object with an error_code), or "".
func serverToolError(content json.RawMessage) string {
	var e struct {
		ErrorCode string `json:"error_code"`
	}
	if json.Unmarshal(content, &e) != nil {
		return ""
	}
	return e.ErrorCode
}
