package anthropic

import (
	"cmp"
	"context"
	"errors"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/guardrail"
)

// TurnModel makes the model of each turn of a chat under server/guardrail, from
// what passed its checks and nothing else (guardrail.Turn.Model). It is for a
// chat whose history is text: with little effort, the prompt cached, and refusal
// (Rules.Refusal) as the answer when Claude itself declines.
func TurnModel(client sdk.Client, modelID, refusal string) func(context.Context, guardrail.Prepared) (agent.Model, error) {
	return func(_ context.Context, p guardrail.Prepared) (agent.Model, error) {
		m := &Model{
			Client: client, ModelID: modelID, System: p.System, Effort: sdk.OutputConfigEffortLow,
			MaxTokens: p.MaxTokens, RefusalText: refusal,
		}
		for _, h := range p.History {
			block := sdk.NewTextBlock(h.Text)
			if h.Role == guardrail.RoleAssistant {
				m.Messages = append(m.Messages, sdk.NewAssistantMessage(block))
			} else {
				m.Messages = append(m.Messages, sdk.NewUserMessage(block))
			}
		}
		m.Messages = append(m.Messages, sdk.NewUserMessage(sdk.NewTextBlock(p.Text)))
		return m, nil
	}
}

// TopicCheck makes the guardrail's topic check (guardrail.Config.Ask) with the
// model modelID, a small one.
func TopicCheck(client sdk.Client, modelID string) func(context.Context, guardrail.Question) (guardrail.Answer, error) {
	return func(ctx context.Context, q guardrail.Question) (guardrail.Answer, error) {
		m := &Model{
			Client: client, ModelID: modelID, System: q.System, Effort: sdk.OutputConfigEffortLow, MaxTokens: q.MaxTokens,
			Messages: []sdk.MessageParam{sdk.NewUserMessage(sdk.NewTextBlock(q.Text))},
		}
		r, err := m.Call(ctx, nil)
		return guardrail.Answer{
			Text: r.Text, Model: cmp.Or(r.Model, modelID), Usage: r.Usage, Refused: r.Refused, CutOff: r.CutOff, Bytes: r.Bytes,
		}, err
	}
}

// ErrorStatus is the HTTP status in a failed call's error, or 0 when it has
// none. Log this and not the error, whose text can hold what the person wrote.
func ErrorStatus(err error) int {
	var answer *sdk.Error
	if errors.As(err, &answer) {
		return answer.StatusCode
	}
	return 0
}
