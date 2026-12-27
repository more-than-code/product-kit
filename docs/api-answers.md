# How a product's JSON API answers

One answer shape for the JSON APIs of the products on the kit, so a client, a test or an agent
that knows one product's API knows how the others refuse. The kit's `server/httpx`
writes these answers; the rules hold whatever writes them.

## The rules

1. **Error envelope.** Every refusal is an HTTP status plus a JSON body `{"error": "<code>"}`. The
   code is a stable `snake_case` word a client can branch on (`not_found`, `invalid_input`,
   `rate_limited`). Extra fields are allowed beside it (for example `resetsAt`). There is no message
   text that a client must parse: words for people are the client's.
2. **Missing or not yours.** A row that does not exist and a row that is not the caller's get the
   same answer, `404 {"error": "not_found"}`, so the answer does not tell anyone that a row exists.
3. **DELETE is idempotent.** A delete answers success for any id, whether the row was there or not.
4. **No false success.** A write that stored nothing never answers 2xx as if it had (apart from
   rule 3).
5. **Unknown fields are ignored** by clients, so adding a field to an answer is not a breaking
   change. Removing or renaming one is.
6. **CORS is off by default.** A product with a lasting cross-origin browser client uses one kit
   middleware that allows the methods its routes register, with the same origin list as
   `session.Config.Origins`. The kit holds no CORS code yet: it is built when a product first has
   such a client. A short-lived block during a port, which copies the old server's headers and is
   deleted with it, is not that client.

## Writing it with the kit

```go
import "github.com/more-than-code/product-kit/server/httpx"

httpx.WriteJSON(w, http.StatusOK, item)
httpx.WriteError(w, http.StatusNotFound, "not_found", nil)
httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", map[string]any{"resetsAt": at})
```

Every request can carry an id and one access-log line:

```go
h := httpx.RequestID(httpx.AccessLog(logger, httpx.LogOptions{})(mux)) // RequestID is opt-in
```

`AccessLog` logs the method (one net/http names, else `other`), the route pattern the `ServeMux` matched (never the path or its
query), the status, the time taken and, under `RequestID`, the request id. A product adds its own
fields (a client address, database counts) with `LogOptions.Fields`; headers, cookies and bodies
are never logged. `RequestID` makes a new UUID for every request, ignores one the client sends,
sets `X-Request-Id` on the answer and puts the id in the context (`RequestIDFrom`).

## An API that is older than these rules

A published API keeps its answers until its own next contract change. Routes that are new follow the
rules from the start. An API with a frozen contract that uses another envelope, such as
`{code, msg, payload}`, may keep it: the web package's `errorText` reads that one too.

A review checks a new or changed route against rules 1 to 4.
