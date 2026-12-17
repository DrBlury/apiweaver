# APIWeaver features

[Start with a quote](../README.md#run-the-example) · [Upgrade to v1](../README.md#upgrading-from-v023) · [Roadmap](../ROADMAP.md)

**v1.0.0 · Go 1.25.4 or newer.** Use individual packages with an existing `net/http` service. To try the whole request path, run `go run ./examples/quotes` from the checkout and open the printed URL. The [calculator](../examples/quotes/main.go) loads an OpenAPI 3.0.3 document. The application supplies the calculation. APIWeaver checks requests, renders problems and serves the explorer.

## What happens to a request?

| Goal | API and defaults | What to check in your service |
| --- | --- | --- |
| Route an operation | [`router.TryNew`](../router/README.md) wraps your handler. `WithSwagger` adds operation, parameter and request body validation. | Validate the spec at startup. Keep your mux routes in sync. Add your own response contract tests. [Server tests](../router/service_test.go) |
| Admit a caller | `WithBearerToken` checks one shared token. `WithAuthenticationFunc` supplies an OpenAPI authenticator. | Define public routes and authorization explicitly. Custom user, tenant and scope checks belong to your service. [Options and ordering](../router/README.md#decide-which-routes-to-protect) |
| Bound work | OpenAPI validation and JSON decoding each default to 1 MiB. The default router timeout is 30 seconds. | Configure both limits. The timeout wraps downstream code after validation. Set network deadlines on `http.Server`. [Example](../examples/quotes/main.go) |
| Decode one value | [`Responder.ReadRequestBody`](../responder/README.md) rejects trailing values. `WithStrictJSON` requires a JSON media type and rejects unknown struct fields. | Documented JSON request bodies also get the router’s [UTF-8 and duplicate-key checks](../router/json_request_test.go). For other JSON input, call [`jsonutil.ValidDocument`](../jsonutil/valid_test.go) on bounded bytes before decoding. |
| Diagnose an error | [`PublicError`](../responder/errors.go) separates the public message from the cause. The router and responder share a request ID. | Match `X-Request-ID` to `traceId`. Filter private causes in `WithErrorReporter`. Review raw 4xx messages. [Tests](../responder/contract_test.go) |
| Let a browser call the API | [CORS](../router/std.go) activates with configured origins. You can list allowed methods, request headers and exposed response headers. | Exercise preflight, denied requests and application errors from the actual origin. Authentication still runs on the application request. |
| Check dependencies | [`info.WithReadinessChecks`](../probe/README.md) shares a two-second default budget across the list. [`probe.Parallel`](../probe/group_test.go) runs independent checks together. | Add the dependencies the service requires. A stalled driver can occupy a check’s slot even after the caller times out. Test recovery. |
| Publish contracts | [`InfoHandler.Register`](../info/README.md#mount-the-routes) adds probes, version and status plus JSON and HTML for each supplied contract. The JSON endpoints support [conditional reads](../info/service_test.go). | Convert specs to UTF-8 JSON objects, validate their meaning separately and set access rules for these routes. The default viewers load third-party assets. |

## What can a developer do in the browser?

Enable `info.WithOfflineOpenAPI()` and `info.WithOfflineAsyncAPI()` to serve viewer assets from the Go binary. Each viewer reads its contract from the running service. Sending a request calls that service and can change its data.

| Task | Supported in the bundled viewers | Boundary |
| --- | --- | --- |
| [Prepare a request](../info/README.md#make-the-first-request) | Search OpenAPI 3 operations. Edit nested JSON, lists and choices in **Fields**, or use **JSON** for exact input. | Public or HTTP bearer access, one value per parameter, `application/json` bodies. Use a separate client for cookies, multipart uploads and repeated query keys. [Form tests](../tests/browser/nested.js) |
| [Take an example with you](../info/README.md#export-a-client-example) | Copy or download Go, curl, Node.js or Python code with placeholders or explicitly selected data. | Review values before export. The downloaded program runs separately. [Client tests](../tests/browser/browser.test.js) |
| [Inspect event paths](../info/README.md#follow-a-request) | Read AsyncAPI 2 and 3 channels, messages and example payloads. Hatch extensions connect routes to channels and downstream handlers. | The graph shows declarations. It cannot confirm delivery. [Graph tests](../tests/browser/catalog.js) |
| [Check a receipt](../info/README.md#retry-a-command) | Open a declared receipt GET, retry pending reads and compare IDs. Copy a Hatch trace command or open [Live flow](../info/README.md#follow-the-request-in-your-local-dashboard) when enabled. | The service owns key retention, replay decisions and receipt storage. The browser never automatically repeats a write. [Receipt fixture](../examples/quotes/browser_test.go) |

## Where Hatch and Protoflow fit

[Hatch](https://github.com/DrBlury/hatch) can generate the Go service, event contracts and deployment files. [Protoflow](https://github.com/DrBlury/protoflow) runs the event handlers. Both use Go 1.26 or newer. APIWeaver itself requires neither. To add an event publisher by hand, [carry the HTTP request ID into the publication](../README.md#connect-an-event-handler).

When testing a submission, check three things independently. Did the server accept it? Did the worker process it? Did the business record change once? An HTTP 202 can only answer the first question.
