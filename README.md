<h1 align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="assets/brand/banner.svg">
    <img src="assets/banner.gif" width="100%" alt="APIWeaver · Studio light moves across a silver and violet ribbon knot">
  </picture>
</h1>

[![Service CI](https://github.com/DrBlury/apiweaver/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/DrBlury/apiweaver/actions/workflows/ci.yml) [![Go reference](https://pkg.go.dev/badge/github.com/drblury/apiweaver.svg)](https://pkg.go.dev/github.com/drblury/apiweaver) [![License](https://img.shields.io/github/license/DrBlury/apiweaver)](LICENSE)

**Build an HTTP API in Go and try it from the same service.** APIWeaver validates requests against OpenAPI, returns JSON problems with request IDs and serves interactive HTTP and event documentation. Bring a `net/http` handler and choose the packages you need.

[Run the example](#run-the-example) · [Explore an API](#explore-an-api) · [Add to a service](#add-to-a-service) · [Connect an event handler](#connect-an-event-handler) · [Upgrade](#upgrading-from-v023) · [Brand kit](assets/brand)

## Run the example

Start the [quote calculator](examples/quotes) with Go 1.25.4 or newer. It binds to loopback and needs no broker or database.

```sh
git clone https://github.com/DrBlury/apiweaver.git
cd apiweaver
go run ./examples/quotes
```

Open the explorer URL printed by the server. It uses port 8080 when free. If another program is there, use the printed port in the curl command below too. The **Fields** editor starts with two units at 1590 cents. Choose **Send request** to calculate the total. The same request works from a second terminal.

```sh
curl -i http://127.0.0.1:8080/quotes \
  -H 'Content-Type: application/json' \
  -d '{"quantity":2,"unit_cents":1590}'
```

[![Two units at 1590 cents return 3180. Zero units return an HTTP 400 problem with a trace ID.](assets/brand/workflow.svg)](examples/quotes/main_test.go)

The first response is `200` with `{"total_cents":3180}`. In **Fields**, change `quantity` to `0`. The editor flags it before sending. Switch to **JSON** and send that value to test server validation. The [validation problem](assets/quote-problem.png) now has status `400` and its `traceId` matches `X-Request-ID`. Use that ID to find the matching log entry. Stop with Ctrl+C.

## Explore an API

[![A request and its 3180-cent response in the bundled HTTP explorer](assets/quote-calculator.png)](info/README.md#explore-a-large-contract)

- Press `/` to search by method, path, operation, parameter or topic. Open a result with Enter. Sending the request is a separate action.
- For a nested request, [edit an address and add line items](info/README.md#edit-an-address-and-a-list-of-items) in **Fields**. Leave an optional property out by clearing **Include**.
- Open **Copy a client example** to copy or save [a caller for your own app](info/README.md#export-a-client-example). Choose Go, curl, Node.js or Python. Templates contain placeholders. Check your fields before choosing **Include request data** for one export. Bearer credentials come from the environment.
- Reopen a recent operation without repeating a write. The page retains up to twelve route templates, timings and statuses. Reloading clears that history.

The [embedded viewers](info/README.md#decide-how-to-serve-documentation) load the contracts from the running service. Enable both offline options to avoid external viewer assets. The default viewers use third-party assets.

## Add to a service

```sh
go get github.com/drblury/apiweaver@main
```

Commit the resolved module version in `go.mod` and `go.sum`. The [working server](examples/quotes/main.go) loads and validates the contract once at startup, mounts the business routes behind the validator and serves the auxiliary endpoints separately.

| Package | Responsibility | Verification |
| --- | --- | --- |
| [router](router/README.md) | OpenAPI validation, bearer authentication, CORS, body limits and request IDs | [HTTP tests](router/service_test.go) |
| [responder](responder/README.md) | Decode one JSON document and separate client-facing errors from private causes | [Response tests](responder/contract_test.go) |
| [info](info/README.md) | Health and readiness routes, version information, OpenAPI and AsyncAPI documents | [Examples](info/example_test.go) |
| [probe](probe/README.md) | Run dependency checks within a deadline | [Group tests](probe/group_test.go) |
| [jsonutil](jsonutil) | Reject duplicate keys and invalid UTF-8 before decoding a JSON fixture | [Validation tests](jsonutil/valid_test.go) |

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

Each provider is a `func() ([]byte, error)` returning a JSON object. The HTML endpoints live at `/info/openapi.html` and `/info/asyncapi.html`. The corresponding `.json` endpoints serve the contracts. `GET /healthz` reports process health. `GET /readyz` runs the configured readiness checks. Protect private documentation at the router or ingress.

## Connect an event handler

[Hatch](https://github.com/DrBlury/hatch) generates services that pair APIWeaver with [Protoflow](https://github.com/DrBlury/protoflow). For an existing service, bind the ID in the handler or in `router.WithTrailingMiddlewares`. A middleware added with `WithMiddlewares` runs before the built-in ID assignment.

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

[![Hatch service in APIWeaver’s event viewer. The pricing handler reads orders.created and forwards to orders.priced.](assets/order-events.png)](info/README.md#follow-a-request)

The **Connected channels** view shows declared inputs, destinations and cycles. It follows up to five hops in each direction. Inspect the example or copy a local `hatch try` command to exercise the handler. For observed deliveries, enable [Hatch tracing](info/README.md#follow-a-request) and run the trace command in your service directory.

### Retry a command

[Declare a receipt route](info/README.md#retry-a-command) and store idempotency keys in your service. Retry an ambiguous submission with the same scope, key and body. The browser polls the receipt with GET and compares the original submission ID. After a reload, re-enter the previous key to retry. Choose **New key** for a separate command.

## Upgrading from v0.2.3

- Go’s standard JSON implementation replaces Sonic. The responder limits input to one MiB and a single document by default. Set matching `WithBodyLimit` and `WithMaxBodyBytes` values for larger payloads. For documented JSON request bodies, the router rejects invalid UTF-8 and duplicate object keys before the handler runs. Strict media types and unknown-field checks on standalone decoders are opt-in.
- OpenAPI operations declaring security require an authenticator. Choose `WithBearerToken` for a shared service token or `WithAuthenticationFunc` for your own security scheme. To exempt a public GET or HEAD route from a global bearer policy, declare `security: []` **and** list its exact path in `WithBearerToken`.
- CORS preflight runs ahead of validation. List the origins, methods and headers your frontend uses. Credentialed requests require explicit origins.
- Unexpected server errors use generic detail. Use `WithErrorReporter` for private diagnostics and `PublicError` for deliberate client messages. Existing callers returning raw 4xx errors should ensure those strings are safe to display.
- OpenAPI and AsyncAPI providers must return UTF-8 JSON objects. Convert YAML before serving it. The default HTTP probe uses a two-second timeout and stops at redirects. A custom client keeps its configured policy.
- APIWeaver assigns request IDs by default. Only enable `WithTrustedRequestIDs` behind a trusted proxy that replaces client-provided IDs.

## Verify a change

Run `go test -race -count=1 ./...`. The [browser checks](tests/browser/browser.test.js) run the quote service, then model delayed receipts, retries, history restoration and missing IDs under a URL prefix. The [development guide](CONTRIBUTING.md) explains how to run all three browser engines and try a real generated service.

[Brand kit](assets/brand) · [Render the animated knot](tools/banner) · [MIT license](LICENSE) · [Hatch explorer attribution](info/assets/HATCH-LICENSE.txt)
