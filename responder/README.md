# JSON requests and problems

Create one responder during startup and share it with handlers and `router.WithResponder`. A failed `ReadRequestBody` already wrote a response. Return immediately and discard the destination.

```go
res := responder.NewResponder(
    responder.WithStrictJSON(),
    responder.WithMaxBodyBytes(64 << 10),
    responder.WithStatusMetadata(409, responder.StatusMetadata{
        Title: "Already reserved",
        LogLevel: slog.LevelInfo,
        LogMsg: "reservation conflict",
    }),
)
```

The following table covers responder-generated responses. Earlier middleware can reject a request before the responder reads it.

| Situation | HTTP response |
| --- | --- |
| Malformed, empty or multiple JSON documents | 400 |
| Unknown struct field in strict mode | 400 |
| Body exceeds the limit, including chunked input | 413 |
| Missing or incompatible media type in strict mode | 415 |
| Caller passed a non-pointer or encoding failed | 500 |

Decoding defaults to one MiB. Use the same byte count for the router and responder. A zero responder limit relies on the enclosing handler to enforce a bound. Strict mode accepts `application/json` and `application/*+json` media types. It uses Go’s `encoding/json` decoder with `DisallowUnknownFields`. Duplicate keys and invalid UTF-8 require a separate check. Use [the router with a documented JSON body](../router/README.md#what-runs-for-each-request), or check bounded input with [`jsonutil.ValidDocument`](../jsonutil/valid.go) before unmarshaling. Validate business rules on the decoded value.

## Keep public errors deliberate

```go
if err := store.Save(r.Context(), value); err != nil {
    res.HandleErrors(w, r, responder.PublicError(503, "Please try again.", err))
    return
}
res.RespondWithJSON(w, r, http.StatusCreated, value)
```

`PublicError` keeps its classification when wrapped. A custom `WithErrorClassifier` can map your own errors to HTTP status codes. Generic 5xx responses omit the cause. Plain 4xx errors use their message, so pass only display-safe text. Use `WithErrorReporter` to observe the underlying error, context and status privately. Any messages you pass directly for logging should already be filtered.

Problems use `application/problem+json`, `Cache-Control: no-store` and an escaped path without the query. Match `traceId` to `X-Request-ID` and the log record. The default router chain assigns an ID on successful requests too. A standalone `RespondWithJSON` call leaves request ID assignment to the caller. HEAD and statuses 204, 205 and 304 have no body.

[Tests](contract_test.go) · [Executable examples](example_test.go) · [Router](../router/README.md)
