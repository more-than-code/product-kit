package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"
)

func decode(input json.RawMessage, v any) error {
	d := json.NewDecoder(bytes.NewReader(input))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

// ToyTools are the spike's only tools: nothing in them reads or writes data.
func ToyTools() []Tool {
	return []Tool{
		{
			Name:        "add",
			Description: "Adds two numbers and returns the sum.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"a": map[string]any{"type": "number"}, "b": map[string]any{"type": "number"}},
				"required":   []string{"a", "b"},
			},
			Run: func(_ context.Context, input json.RawMessage) (any, error) {
				var in struct{ A, B *float64 }
				if err := decode(input, &in); err != nil || in.A == nil || in.B == nil {
					return nil, errors.New("input must be {\"a\": number, \"b\": number}")
				}
				return map[string]float64{"sum": *in.A + *in.B}, nil
			},
		},
		{
			Name:        "wait",
			Description: "Waits the given number of seconds (1 to 60) and returns when it is done. Use it only when asked to wait.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": 60}},
				"required":   []string{"seconds"},
			},
			Run: func(ctx context.Context, input json.RawMessage) (any, error) {
				var in struct{ Seconds int }
				if err := decode(input, &in); err != nil || in.Seconds < 1 || in.Seconds > 60 {
					return nil, errors.New("input must be {\"seconds\": 1 to 60}")
				}
				select {
				case <-time.After(time.Duration(in.Seconds) * time.Second):
					return map[string]int{"waited": in.Seconds}, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
		},
	}
}
