// The recorder is its own module, so the API key's host builds it alone and
// server/llm keeps no command. It always uses the source beside it.
module github.com/more-than-code/product-kit/server/llm/anthropic/internal/record

go 1.25.0

require (
	github.com/anthropics/anthropic-sdk-go/v2 v2.18.0
	github.com/more-than-code/product-kit/server v0.5.0
	github.com/more-than-code/product-kit/server/llm v0.0.0
)

require (
	github.com/bahlo/generic-list-go v0.2.0 // indirect
	github.com/buger/jsonparser v1.1.2 // indirect
	github.com/go-logr/logr v1.4.2 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/invopop/jsonschema v0.14.0 // indirect
	github.com/pb33f/ordered-map/v2 v2.3.1 // indirect
	github.com/standard-webhooks/standard-webhooks/libraries v0.0.1 // indirect
	github.com/tidwall/gjson v1.18.0 // indirect
	github.com/tidwall/match v1.1.1 // indirect
	github.com/tidwall/pretty v1.2.1 // indirect
	github.com/tidwall/sjson v1.2.5 // indirect
	go.opentelemetry.io/auto/sdk v1.1.0 // indirect
	go.opentelemetry.io/otel v1.33.0 // indirect
	go.opentelemetry.io/otel/metric v1.33.0 // indirect
	go.opentelemetry.io/otel/trace v1.33.0 // indirect
	go.yaml.in/yaml/v4 v4.0.0-rc.2 // indirect
	golang.org/x/sync v0.20.0 // indirect
)

replace (
	github.com/more-than-code/product-kit/server => ../../../..
	github.com/more-than-code/product-kit/server/llm => ../../..
)
