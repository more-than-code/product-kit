package price

// Claude is Anthropic's first-party list prices for the Claude models that
// are not retired, read from
// https://platform.claude.com/docs/en/about-claude/pricing on 2026-12-23.
// Claude on Bedrock and Vertex is billed by those platforms at their own
// prices, and the US-only inference multiplier (1.1x), fast mode, batch
// prices and code execution hours are not here. Web search is $10 per
// thousand searches.
//
// The rows apply from any time (zero From). When Anthropic changes a price,
// the kit adds a row dated from the change and releases a patch; a product
// that cannot wait adds the row to its own list.
//
// Each call returns a new slice, so a caller may change it.
func Claude() []Row {
	return []Row{
		claude("claude-fable-5-2", 8, 0.20, 40),
		claude("claude-mythos-5-2", 8, 0.20, 40),
		claude("claude-fable-5-1", 10, 0.25, 50),
		claude("claude-mythos-5-1", 10, 0.25, 50),
		claude("claude-fable-5", 10, 1, 50),
		claude("claude-mythos-5", 10, 1, 50),
		claude("claude-opus-5-6", 4, 0.20, 20),
		claude("claude-opus-5-5", 4, 0.20, 20),
		claude("claude-opus-5", 5, 0.50, 25),
		claude("claude-opus-4-8", 5, 0.50, 25),
		claude("claude-opus-4-7", 5, 0.50, 25),
		claude("claude-opus-4-6", 5, 0.50, 25),
		claude("claude-opus-4-5", 5, 0.50, 25),
		claude("claude-sonnet-5-6", 2, 0.10, 10),
		claude("claude-sonnet-5-5", 2, 0.10, 10),
		claude("claude-sonnet-5", 2, 0.20, 10),
		claude("claude-sonnet-4-6", 3, 0.30, 15),
		// Prompts over 100,000 tokens (input, cache reads and cache writes
		// of one request) pay the higher prices for all their tokens.
		withLong(claude("claude-haiku-5-5", 0.10, 0.01, 0.50), 100_000, rates(0.50, 0.05, 2.50)),
		claude("claude-haiku-4-5", 1, 0.10, 5),
	}
}

// claude is a token row at Anthropic's usual cache-write multipliers:
// 5-minute writes at 1.25x input and 1-hour writes at 2x. Cache reads vary
// by model, so they are given.
func claude(model string, input, cacheRead, output float64) Row {
	return Row{Model: model, Unit: UnitTokens, Tokens: rates(input, cacheRead, output)}
}

func rates(input, cacheRead, output float64) TokenRates {
	return TokenRates{
		Input:               input,
		CacheRead:           cacheRead,
		CacheWrite5m:        input * 1.25,
		CacheWrite1h:        input * 2,
		Output:              output,
		PerThousandSearches: 10,
	}
}

func withLong(r Row, over int64, long TokenRates) Row {
	r.LongOver = over
	r.Long = long
	return r
}
