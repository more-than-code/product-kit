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
//
// Call runs one call with no tools outside a turn (a title, a recap, a JSON
// answer), with the same prompt, effort, fallback and usage rules.
package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"
	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/uistream"
)

var _ agent.Model = (*Model)(nil)

// Model is an agent.Model on the Claude Messages API.
type Model struct {
	Client sdk.Client
	// ModelID is the Claude model id, such as "claude-haiku-5-5".
	ModelID string
	// System is the system prompt, cached with the tools by Stream (not by
	// Call). Set System or
	// SystemBlocks, not both.
	System string
	// SystemBlocks is the system prompt in blocks, in place of System, so
	// the parts that change on every turn can follow the cached ones
	// uncached. At most MaxCachedSystemBlocks of them may set Cache.
	SystemBlocks []SystemBlock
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
	// Fallbacks asks the API to answer a refused call from the model
	// Anthropic recommends for the refusal's category (fallbacks "default",
	// beta server-side-fallback-2026-07-01). It is not sent for a Haiku
	// model, which has no server-side fallback. Step.Model and Reply.Model
	// name the model that answered; usage is what the API reports for the
	// answer.
	Fallbacks bool
	// RefusalText, when set, ends a refused agent step with a text part
	// holding it and finish reason FinishContentFilter. Empty keeps the
	// refusal's finish reason "other" and adds no text. Call does not use
	// it: Reply.Refused tells the app.
	RefusalText string
	// Messages is the conversation so far. The app sets the turns before
	// this one and the user's message; Stream, Call and AddResults append to
	// it. Images go in as sdk.NewImageBlockBase64 blocks.
	Messages []sdk.MessageParam

	// container is the last code execution container of this turn (web
	// search runs in one), sent back on each later call.
	container string
}

// FinishContentFilter is the finish reason of a refused step when
// RefusalText is set, and of a refused Call: the AI SDK's "content-filter".
const FinishContentFilter = "content-filter"

// MaxCachedSystemBlocks is how many SystemBlocks may set Cache: the API
// takes four cache marks, and the conversation's own takes the fourth.
const MaxCachedSystemBlocks = 3

// fallbackBeta is the beta header the fallbacks parameter needs.
const fallbackBeta = sdk.AnthropicBetaServerSideFallback2026_07_01

// SystemBlock is one block of a system prompt given in blocks.
type SystemBlock struct {
	Text string
	// Cache puts a cache mark after this block, so the prompt up to here
	// (tools included) is read from the cache on the next call.
	Cache bool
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

// params builds the request. cache adds the marks for the conversation and
// System, which a one-shot Call leaves out; a SystemBlock's own Cache is
// sent either way.
func (m *Model) params(req agent.Request, cache bool) sdk.MessageNewParams {
	adaptive := sdk.ThinkingConfigAdaptiveParam{Display: sdk.ThinkingConfigAdaptiveDisplaySummarized}
	p := sdk.MessageNewParams{
		Model:     m.ModelID,
		MaxTokens: m.MaxTokens,
		Thinking:  sdk.ThinkingConfigParamUnion{OfAdaptive: &adaptive},
		Messages:  m.Messages,
	}
	if cache {
		// Caches the conversation so far, so the next step and turn read it.
		p.CacheControl = sdk.NewCacheControlEphemeralParam()
	}
	if m.System != "" {
		tb := sdk.TextBlockParam{Text: m.System}
		if cache {
			tb.CacheControl = sdk.NewCacheControlEphemeralParam()
		}
		p.System = []sdk.TextBlockParam{tb}
	}
	for _, b := range m.SystemBlocks {
		tb := sdk.TextBlockParam{Text: b.Text}
		if b.Cache {
			tb.CacheControl = sdk.NewCacheControlEphemeralParam()
		}
		p.System = append(p.System, tb)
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
			InputSchema:         toolSchema(t),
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

// check refuses a Model the API would refuse, before any call.
func (m *Model) check() error {
	if m.System != "" && len(m.SystemBlocks) > 0 {
		return errors.New("anthropic: set System or SystemBlocks, not both")
	}
	cached := 0
	for _, b := range m.SystemBlocks {
		if b.Cache {
			cached++
		}
	}
	if cached > MaxCachedSystemBlocks {
		return fmt.Errorf("anthropic: %d cached system blocks, at most %d", cached, MaxCachedSystemBlocks)
	}
	return nil
}

// requestOptions adds the fallbacks parameter and its beta header when
// Fallbacks is set and the model has a server-side fallback.
func (m *Model) requestOptions() []option.RequestOption {
	if !m.Fallbacks || strings.HasPrefix(m.ModelID, "claude-haiku") {
		return nil
	}
	return []option.RequestOption{
		option.WithHeaderAdd("anthropic-beta", string(fallbackBeta)),
		option.WithJSONSet("fallbacks", "default"),
	}
}

// fallbackTo returns the model a fallback block hands the answer to.
func fallbackTo(raw string) string {
	var f struct {
		To struct {
			Model string `json:"model"`
		} `json:"to"`
	}
	_ = json.Unmarshal([]byte(raw), &f)
	return f.To.Model
}

// replyParam is the reply as it goes back in the next request. After a
// fallback, the blocks before the last fallback block that the API does not
// take back are left out: thinking, tool calls, provider tool calls without
// their result, and any block type this package does not know. The fallback
// block stays where it was.
func replyParam(msg sdk.Message) sdk.MessageParam {
	last := -1
	for i, cb := range msg.Content {
		if cb.Type == "fallback" {
			last = i
		}
	}
	if last < 0 {
		return msg.ToParam()
	}
	answered := map[string]bool{}
	for _, cb := range msg.Content {
		if strings.HasSuffix(cb.Type, "_tool_result") && cb.ToolUseID != "" {
			answered[cb.ToolUseID] = true
		}
	}
	kept := msg
	kept.Content = nil
	for i, cb := range msg.Content {
		if i < last {
			switch {
			case cb.Type == "text", cb.Type == "fallback", strings.HasSuffix(cb.Type, "_tool_result"):
			case cb.Type == "server_tool_use" && answered[cb.ID]:
			default:
				continue
			}
		}
		kept.Content = append(kept.Content, cb)
	}
	return kept.ToParam()
}

// toolSchema is the tool's SchemaJSON as written, keys in order, when set,
// and otherwise its Schema.
func toolSchema(t agent.Tool) sdk.ToolInputSchemaParam {
	if len(t.SchemaJSON) > 0 {
		return param.Override[sdk.ToolInputSchemaParam](t.SchemaJSON)
	}
	return inputSchema(t.Schema)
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

// addNote appends a PrepareStep note to Messages, where it stays: a
// message sent once and dropped from the next request would be a history
// edit, which misses the cache and can invalidate later thinking blocks.
// It goes after the conversation as a system message, which follows the
// user's message, the step's tool results or a paused server tool use, as
// the API requires. A model that does not take mid-conversation system
// messages (Claude Sonnet 5 and models before Opus 4.8, or Sonnet 5.5 with
// Fallbacks, which may fall back to Sonnet 5) gets it as a text block at
// the end of the last user message instead, or a user message of its own
// after a paused step.
func (m *Model) addNote(note string) {
	if systemNotes(m.ModelID, m.Fallbacks) {
		m.Messages = append(m.Messages, sdk.MessageParam{OfSystem: &sdk.SystemMessageParam{
			Content: []sdk.TextBlockParam{{Text: note}},
		}})
		return
	}
	if n := len(m.Messages); n > 0 && m.Messages[n-1].OfUser != nil {
		u := *m.Messages[n-1].OfUser
		u.Content = append(u.Content[:len(u.Content):len(u.Content)], sdk.NewTextBlock(note))
		m.Messages[n-1] = sdk.MessageParam{OfUser: &u}
		return
	}
	m.Messages = append(m.Messages, sdk.NewUserMessage(sdk.NewTextBlock(note)))
}

// systemNotes reports whether a model takes mid-conversation system
// messages: Opus 4.8 and later, Fable, Mythos, Sonnet 5.5 and Haiku 5.5,
// not Sonnet 5. Sonnet 5.5 with Fallbacks may be answered by Sonnet 5.
func systemNotes(model string, fallbacks bool) bool {
	switch {
	case strings.HasPrefix(model, "claude-sonnet-5-5"):
		return !fallbacks
	case strings.HasPrefix(model, "claude-opus-5"), strings.HasPrefix(model, "claude-opus-4-8"),
		strings.HasPrefix(model, "claude-fable-"), strings.HasPrefix(model, "claude-mythos-"),
		strings.HasPrefix(model, "claude-haiku-5-5"):
		return true
	}
	return false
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
	if err := m.check(); err != nil {
		return agent.Step{}, err
	}
	if req.Note != "" {
		m.addNote(req.Note)
	}
	stream := m.Client.Messages.NewStreaming(ctx, m.params(req, true), m.requestOptions()...)
	defer stream.Close()
	output := m.ServerToolOutput
	if output == nil {
		output = DefaultServerToolOutput
	}
	msg := sdk.Message{}
	blocks := map[int64]*open{}
	var res agent.Step
	// pending are provider tool calls whose result has not come yet.
	pending := map[string]bool{}
	fallbackModel := ""
	answeredBy := func() string {
		if fallbackModel != "" {
			return fallbackModel
		}
		return string(msg.Model)
	}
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
			} else {
				pending[b.callID] = true
			}
		}
	}
	// closeOpen closes the blocks still open, in order.
	closeOpen := func() []*open {
		left := make([]int64, 0, len(blocks))
		for i := range blocks {
			left = append(left, i)
		}
		slices.Sort(left)
		closed := make([]*open, 0, len(left))
		for _, i := range left {
			closeBlock(blocks[i])
			closed = append(closed, blocks[i])
			delete(blocks, i)
		}
		return closed
	}
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			res.Usage, res.Model = usage(msg.Usage), answeredBy()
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
			case "fallback":
				// The model declined and another one continues the answer.
				// What streamed before stays shown, but the tool calls
				// before the boundary are not run, and the provider's are
				// closed: neither goes back to the model.
				fallbackModel = fallbackTo(cb.RawJSON())
				closeOpen()
				const why = "not run: the answer moved to another model"
				for id := range pending {
					w.Chunk(uistream.ToolOutputError{Type: "tool-output-error", ToolCallID: id, ErrorText: why, ProviderExecuted: true})
				}
				clear(pending)
				for _, c := range res.Calls {
					w.Chunk(uistream.ToolOutputError{Type: "tool-output-error", ToolCallID: c.ID, ErrorText: why})
				}
				res.Calls = nil
			default:
				// A provider tool's result (web search, the code execution
				// step web search runs in, web fetch) completes its part.
				if strings.HasSuffix(cb.Type, "_tool_result") && cb.ToolUseID != "" {
					var raw struct {
						Content json.RawMessage `json:"content"`
					}
					_ = json.Unmarshal([]byte(cb.RawJSON()), &raw)
					delete(pending, cb.ToolUseID)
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
	res.Usage, res.Model = usage(msg.Usage), answeredBy()
	if err := stream.Err(); err != nil {
		return res, err
	}
	// A block cut off by max_tokens gets no content_block_stop (recorded in
	// testdata/anthropic/max-tokens.sse): close what is still open, in
	// order, so no part is left running.
	for _, b := range closeOpen() {
		if b.kind == "server-tool" {
			delete(pending, b.callID)
			w.Chunk(uistream.ToolOutputError{Type: "tool-output-error", ToolCallID: b.callID, ErrorText: "not run: the answer was cut off", ProviderExecuted: true})
		}
	}
	m.Messages = append(m.Messages, replyParam(msg))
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
		if m.RefusalText != "" {
			id := fmt.Sprintf("s%d-refusal", req.Step)
			w.TextStart(id)
			w.TextDelta(id, m.RefusalText)
			w.TextEnd(id)
			res.Finish = FinishContentFilter
		}
	default:
		res.Finish = uistream.FinishStop
	}
	return res, nil
}

// Reply is what Call returns.
type Reply struct {
	// Text is the answer's text, every text block joined, without the
	// thinking. After a fallback it holds what streamed before the boundary
	// and the fallback model's continuation, as the client saw them.
	Text string
	// Finish is a uistream finish reason: FinishStop, FinishLength,
	// FinishContentFilter for a refusal, or FinishOther.
	Finish string
	// Refused is set when the call (and any fallback) declined; Text is
	// then empty or a partial answer to discard.
	Refused bool
	// Model is the model that answered (a fallback's, after one).
	Model string
	Usage agent.Usage
	// CutOff is set when the call ended by an error or ctx, so the output
	// count is missing or short; Bytes is the text streamed until then, as
	// in agent.ModelCall.
	CutOff bool
	Bytes  int64
}

// Call runs one Messages call with no tools (WebSearchMaxUses is not used)
// over System or SystemBlocks and Messages, with adaptive thinking, Effort,
// MaxTokens and Fallbacks, and appends the reply to Messages. It is meant for
// a single call, so it sends no cache mark for the conversation or System (a
// cache write that is never read back costs 1.25 times the input); a
// SystemBlock that sets Cache keeps its mark, for a prefix many calls share.
// It streams, so a large MaxTokens does not hit a request timeout; onText,
// when not nil, is called with each text delta as it comes, in order. On an error (ctx ended,
// the API failed) the Reply holds what came so far, with CutOff set. Give it
// a history without tool_use or tool_result blocks: with no tools on offer,
// the API refuses one that has them.
func (m *Model) Call(ctx context.Context, onText func(delta string)) (Reply, error) {
	if err := m.check(); err != nil {
		return Reply{}, err
	}
	p := m.params(agent.Request{}, false)
	p.Tools = nil
	stream := m.Client.Messages.NewStreaming(ctx, p, m.requestOptions()...)
	defer stream.Close()
	msg := sdk.Message{}
	var text strings.Builder
	var r Reply
	fallbackModel := ""
	done := func(err error) (Reply, error) {
		r.Text, r.Usage, r.Model = text.String(), usage(msg.Usage), string(msg.Model)
		if fallbackModel != "" {
			r.Model = fallbackModel
		}
		r.Bytes = int64(text.Len())
		r.CutOff = err != nil
		return r, err
	}
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return done(err)
		}
		switch {
		case ev.Type == "content_block_start" && ev.ContentBlock.Type == "fallback":
			fallbackModel = fallbackTo(ev.ContentBlock.RawJSON())
		case ev.Type == "content_block_delta" && ev.Delta.Type == "text_delta":
			text.WriteString(ev.Delta.Text)
			if onText != nil {
				onText(ev.Delta.Text)
			}
		}
	}
	if err := stream.Err(); err != nil {
		return done(err)
	}
	m.Messages = append(m.Messages, replyParam(msg))
	switch msg.StopReason {
	case sdk.StopReasonMaxTokens, sdk.StopReasonModelContextWindowExceeded:
		r.Finish = uistream.FinishLength
	case sdk.StopReasonRefusal:
		r.Finish, r.Refused = FinishContentFilter, true
	case sdk.StopReasonEndTurn, sdk.StopReasonStopSequence:
		r.Finish = uistream.FinishStop
	default:
		r.Finish = uistream.FinishOther
	}
	return done(nil)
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
