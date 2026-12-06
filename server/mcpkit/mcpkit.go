// Package mcpkit builds a product's /mcp endpoint: the Streamable HTTP
// handler of the official MCP Go SDK, stateless, with JSON responses, a fresh
// server per request and one schema cache for all of them, plus a call log of
// one record per request.
//
// The package never authenticates anything. The product's guard runs before
// the handler, verifies the bearer and puts the caller in the request's
// context; Bind reads it from there, adds that caller's tools and names the
// caller for the log.
//
// The SDK's DNS-rebinding check is off (DisableLocalhostProtection): it
// refuses a non-loopback Host on a loopback listener, which is how the
// products run behind their edge proxy. The product must route only its MCP
// host to this handler.
package mcpkit

import (
	"net/http"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Options are a product's choices for its /mcp endpoint.
type Options struct {
	// Implementation names the server (Name, Title, Version). Required.
	Implementation *sdk.Implementation
	// Instructions is the server instructions text sent at initialize.
	Instructions string
	// MaxBodyBytes caps one request's body; 0 keeps the SDK default (4 MiB).
	MaxBodyBytes int64
	// Middleware is extra receiving middleware, run inside the call log, in
	// order (the first runs first).
	Middleware []sdk.Middleware
	// Log receives one Call per request, and a Slow one for a call still
	// running after 90 seconds. It may be called from another goroutine.
	// nil logs nothing.
	Log func(Call)
}

// Caller is who a request acts for. It is used for the call log only.
type Caller struct{ UserID, ClientID string }

// Bind adds the request's tools to srv and names its caller. ok false means
// the product's guard did not run: the request gets no server, and the SDK
// answers 400.
type Bind func(r *http.Request, srv *sdk.Server) (c Caller, ok bool)

// NewHandler returns the Streamable HTTP handler: stateless, JSON responses,
// a fresh server per request bound by bind, one schema cache for all of them.
// No state crosses requests or callers.
func NewHandler(opt Options, bind Bind) http.Handler {
	if opt.Implementation == nil {
		panic("mcpkit: Options.Implementation is required")
	}
	impl := *opt.Implementation
	cache := sdk.NewSchemaCache()
	mw := append([]sdk.Middleware{logMiddleware}, opt.Middleware...)
	h := sdk.NewStreamableHTTPHandler(func(r *http.Request) *sdk.Server {
		im := impl
		s := sdk.NewServer(&im, &sdk.ServerOptions{SchemaCache: cache, Instructions: opt.Instructions})
		s.AddReceivingMiddleware(mw...)
		c, ok := bind(r, s)
		if !ok {
			return nil
		}
		if cl := callLogFrom(r.Context()); cl != nil {
			cl.set(func(l *callLog) { l.user, l.client = c.UserID, c.ClientID })
		}
		return s
	}, &sdk.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		DisableLocalhostProtection: true,
		MaxRequestBodyBytes:        opt.MaxBodyBytes,
	})
	if opt.Log == nil {
		return h
	}
	return withCallLog(opt.Log, h)
}
