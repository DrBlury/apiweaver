<h1 align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="assets/banner.jpg">
    <img src="assets/banner.gif" width="100%" alt="APIWeaver · Studio light moves across a silver and violet ribbon knot">
  </picture>
</h1>

[![Service CI](https://github.com/DrBlury/apiweaver/actions/workflows/ci.yml/badge.svg)](https://github.com/DrBlury/apiweaver/actions/workflows/ci.yml) [![Go reference](https://pkg.go.dev/badge/github.com/drblury/apiweaver.svg)](https://pkg.go.dev/github.com/drblury/apiweaver) [![License](https://img.shields.io/github/license/DrBlury/apiweaver)](LICENSE)

**Build a Go HTTP service you can inspect from the first request.** APIWeaver checks requests against OpenAPI, returns JSON problems with request IDs, serves health checks, and renders interactive HTTP and event documentation. Each package works with `net/http`.

[Run the example](#run-the-example) · [Add to a service](#add-to-a-service) · [Connect an event handler](#connect-an-event-handler) · [Upgrade](#upgrading-from-v023) · [Contribute](CONTRIBUTING.md)

## Run the example

With Go 1.25.4 or newer, start the [quote calculator](examples/quotes) from a checkout.

```sh
git clone https://github.com/DrBlury/apiweaver.git
cd apiweaver
go run ./examples/quotes
```

Open the [local explorer](http://127.0.0.1:8080/info/openapi.html) and send the sample request. The explorer, schema and handler all run on loopback. You can also use a second terminal.

```sh
curl -i http://127.0.0.1:8080/quotes \
  -H 'Content-Type: application/json' \
  -d '{"quantity":2,"unit_cents":1590}'
```

Expect `200` and `{"total_cents":3180}`. Change `quantity` to `0`. The response is now `400 application/problem+json`. Its `traceId` matches `X-Request-ID` in the response headers. The [HTTP integration test](examples/quotes/main_test.go) exercises the same flow and shutdown. Stop the example with Ctrl+C.

![The quote calculator running in APIWeaver’s offline explorer with two units totaling 3180 cents](assets/quote-calculator.png)

## Add to a service

```sh
go get github.com/drblury/apiweaver@main
```

Go records a concrete module version in `go.mod`. Commit it with `go.sum`. Use the import paths in the [working example](examples/quotes/main.go) for the packages you need.

| Package | Start here |
| --- | --- |
| [router](router/README.md) | Validate operations, configure CORS and authentication, limit body size and assign request IDs. |
| [responder](responder/README.md) | Decode one JSON document and separate a public problem from its private cause. |
| [info](info/README.md) | Mount health, readiness, version and API documents, including two offline explorers. |
| [probe](probe/README.md) | Check independent dependencies in parallel within a deadline. |
| [jsonutil](jsonutil) | Use `jsonutil.ValidDocument` to check fixtures for duplicate keys and invalid UTF-8 before decoding. |

### Start with one handler

```go
res := responder.NewResponder(
    responder.WithStrictJSON(),
    responder.WithMaxBodyBytes(16 << 10),
)
mux := http.NewServeMux()
mux.HandleFunc("POST /labels", func(w http.ResponseWriter, r *http.Request) {
    var input struct {
        Label string `json:"label"`
    }
    if !res.ReadRequestBody(w, r, &input) {
        return
    }
    if strings.TrimSpace(input.Label) == "" {
        res.HandleErrors(w, r, responder.PublicError(422, "Enter a label.", nil))
        return
    }
    res.RespondWithJSON(w, r, http.StatusOK, input)
})
handler, err := router.TryNew(mux, router.WithResponder(res))
```

Handle `err` before mounting `handler`. To validate a whole API, load and validate your document once at startup and pass it to `router.WithSwagger`. Define every route behind that validator in the document. The quote example mounts the auxiliary endpoints separately.

### Serve both contracts

```go
docs := info.NewInfoHandler(
    info.WithSwaggerProvider(spec.MarshalJSON),
    info.WithAsyncAPIProvider(eventcontract.JSON),
    info.WithOfflineOpenAPI(),
    info.WithOfflineAsyncAPI(),
    info.WithReadinessChecks(events.Ready),
    info.WithProbeTimeout(2*time.Second),
)
docs.Register(mux)
```

Each provider is a `func() ([]byte, error)` returning a JSON object. The HTML endpoints live at `/info/openapi.html` and `/info/asyncapi.html`. The corresponding `.json` endpoints serve the contracts. `GET /healthz` reports process health. `GET /readyz` reports whether dependencies can handle work.

## Connect an event handler

[Hatch](https://github.com/DrBlury/hatch) generates services that pair APIWeaver with [Protoflow](https://github.com/DrBlury/protoflow). For an existing service, bind the ID once in a router middleware or carry it into the publisher in your handler.

```go
id := responder.RequestIDFromContext(r.Context())
ctx := protoflow.ContextWithCorrelationID(r.Context(), id)
if err := events.PublishJSON(ctx, "orders.created", order, nil); err != nil {
    res.HandleErrors(w, r, responder.PublicError(503, "Try again later.", err))
    return
}
res.RespondWithJSON(w, r, http.StatusAccepted, map[string]string{"id": order.ID})
```

Use `protoflow.CorrelationIDFromContext(ctx)` in a consumer to trace delivery. Keep the order ID separate so that retries and follow-up HTTP requests can refer to the same order. APIWeaver itself has no broker or Protoflow dependency.

The [offline event explorer](info/README.md#follow-a-request) links an HTTP operation to the topic it publishes. Follow the downstream handler, inspect an example and copy a command to exercise the handler locally.

For asynchronous commands, [declare the receipt route](info/README.md#retry-a-command). The HTTP explorer keeps the same idempotency key across retries and checks the final receipt against the original submission ID.

![Generated order event contract with publisher, consumer, next channel and replay command](assets/order-events.png)

## Upgrading from v0.2.3

- Go’s standard JSON implementation replaces Sonic. HTTP decoding limits input to one MiB and a single document by default. Set matching `WithBodyLimit` and `WithMaxBodyBytes` values for larger payloads. For documented JSON request bodies, the router rejects invalid UTF-8 and duplicate object keys before the handler runs. Strict media types and unknown-field checks on standalone decoders are opt-in.
- OpenAPI operations declaring security require an authenticator. Choose `WithBearerToken` for a shared service token or `WithAuthenticationFunc` for your own security scheme. Mark public operations `security: []`.
- CORS preflight runs ahead of validation. List the origins, methods and headers your frontend uses. Credentialed requests require explicit origins.
- Unexpected server errors use generic detail. Use `WithErrorReporter` for private diagnostics and `PublicError` for deliberate client messages. Existing callers returning raw 4xx errors should ensure those strings are safe to display.
- OpenAPI and AsyncAPI providers must return UTF-8 JSON objects. Convert YAML before serving it. The default HTTP probe uses a two-second timeout and stops at redirects. A custom client keeps its configured policy.
- APIWeaver assigns request IDs by default. Only enable `WithTrustedRequestIDs` behind a trusted proxy that replaces client-provided IDs.

[Development guide](CONTRIBUTING.md) · [Render the animated knot](tools/banner) · [MIT license](LICENSE) · [Hatch explorer attribution](info/assets/HATCH-LICENSE.txt)
