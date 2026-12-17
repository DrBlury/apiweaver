# Service endpoints

[APIWeaver](../README.md) · [Features and limits](../docs/FEATURES.md) · [Readiness checks](../probe/README.md) · [Executable examples](example_test.go)

Start with `go run ./examples/quotes` from the repository root. Open the explorer URL printed in your terminal and send the sample quote. Switch to **JSON** and change `quantity` to `0`. Send it again and use the response’s `X-Request-ID` to find the corresponding problem. The [example server](../examples/quotes/main.go) loads and validates the contract once at startup.

## Mount the routes

The following helper accepts a validated OpenAPI provider, an optional AsyncAPI provider, and a service readiness function. Pass `nil` for either document to omit its two endpoints.

```go
package service

import (
    "net/http"
    "time"

    "github.com/drblury/apiweaver/info"
)

func RegisterInfo(mux *http.ServeMux, version string, ready info.ProbeFunc,
    requests info.SwaggerProvider, events info.AsyncAPIProvider) {
    h := info.NewInfoHandler(
        info.WithInfoProvider(func() any {
            return map[string]string{"version": version}
        }),
        info.WithReadinessChecks(ready),
        info.WithProbeTimeout(time.Second),
        info.WithSwaggerProvider(requests),
        info.WithAsyncAPIProvider(events),
        info.WithOfflineOpenAPI(),
        info.WithOfflineAsyncAPI(),
    )
    h.Register(mux)
}
```

`Register` uses exact `GET` patterns, which also accept `HEAD`. Call it once per mux. Use individual handler methods when the endpoints need different access controls. If a validator wraps the whole mux, include these routes in its contract. Alternatively, register the auxiliary endpoints on an outer mux and mount the validated business routes under it.

| Route | Successful GET | When mounted |
| --- | --- | --- |
| `/healthz` | `{"status":"ok"}` after liveness checks | Always |
| `/readyz` | `{"status":"ready"}` after readiness checks | Always |
| `/info/status` | `{"status":"HEALTHY"}` without running checks | Always |
| `/info/version` | Public metadata from `WithInfoProvider`, default `{}` | Always |
| `/info/openapi.json` · `/info/openapi.html` | HTTP contract and viewer | `WithSwaggerProvider` |
| `/info/asyncapi.json` · `/info/asyncapi.html` | Event contract and viewer | `WithAsyncAPIProvider` |

Keep credentials and configuration out of metadata. The helper adds no authentication. Restrict access to documentation and version details when they describe private services.

## Wire Hatch and Protoflow

[Hatch](https://github.com/DrBlury/hatch) services with infrastructure endpoints use `info.WithHatchExplorer(projectName)` in place of `WithOfflineOpenAPI()`. Pass `spec.MarshalJSON` and `eventcontract.JSON` as the document providers. The generated application’s `logic.Ready` checks [Protoflow](https://github.com/DrBlury/protoflow) and storage. Register `logic.Ready` once so a single probe request runs each check once.

With both providers and offline viewers enabled, **Events** and **HTTP API** link the two documents. The event viewer shows AsyncAPI 3 send and receive operations, AsyncAPI 2 publish and subscribe operations, message schemas, required fields and examples. A Hatch message with `x-hatch-operation-id` links directly to the corresponding HTTP operation. Inspecting an event never sends it to a broker.

Use **Theme** in either offline viewer to switch between **System**, **Light**, and **Dark**. The choice applies to the current page; a reload follows the system again. The viewers do not store the theme or request inputs in the browser.

## Make the first request

1. Open a route. The explorer suggests body values from the OpenAPI contract and can prefill example path parameters except for DELETE. Supply required header and query values yourself. Read the selected method and path before sending. A POST, PUT, PATCH or DELETE can change real data.
2. **Fields** starts with the contract’s example. Use the controls for text, choices, numbers, booleans, lists of text and nested records. Turn **Include** off to omit an optional field. A value of `false` or `0` still counts as a supplied value. The form checks basic lengths and bounds. Server validation still applies.
3. Switch to **JSON** for deliberate negative tests, unmodeled properties or exact numeric text. Pasted raw JSON stays in JSON mode if the form detects a repeated property name or an unsafe integer. Large numeric examples in the contract itself can already have been rounded by the browser. Enter exact digits in the raw editor. **Reset** returns to the operation’s example. It does not undo a write.
4. For a bearer route in a local Hatch service, open the project’s `.env`. Paste the value of `HATCH_API_TOKEN` into **Bearer token**, without the variable name, quotation marks or `Bearer` prefix. The API key and the dashboard keys serve different roles. For another service, obtain the bearer token from the API owner.
5. Where the contract lists a public, parameter-free `GET /readyz`, **Check connection without a token** checks readiness on an authenticated form without replacing your draft or submitting it. A ready server can still refuse a request. **Send request** sends the selected operation.
6. Read **Response** before sending again. HTTP 202 means the server accepted the request for processing. If the service offers **Open receipt** or **Open Live flow**, use that to check what happened next. **Edit request** returns to the current draft. It keeps your values and does not send anything.

A malformed JSON body or a missing token stops the request locally. HTTP 401 means the service received the request and rejected the credentials. The explorer points to the token field and keeps your other entries. If you have already moved on when a slow reply arrives, look under **Response** for the result.

In a Hatch explorer, application endpoints appear first. Choose **Show health & docs** to see the rest. A search or HTTP method filter also includes those routes.

### Edit an address and a list of items

In this [shipping test](../tests/browser/nested.js), a single request includes a destination, a service level and line items. Choose a shipping method from the list. Select **Add item** for another line. A new line uses the contract’s example values. Check the SKU and quantity before sending. **Remove** is available above the minimum count. Fold a finished item by pressing its heading. If an input is invalid, the form opens that item and focuses the problem.

[![A two-item shipment accepted by a local Hatch webhook, with a request ID for Protoflow](../assets/shipment-fields.png)](../assets/shipment-fields.png)

For a compact form, use up to 32 properties per object, five levels and 64 fields across the expanded request. The editor supports up to 40 object rows per list and 32 distinct text choices per selector. Larger payloads, sensitive field names, nullable values, composed schemas and examples that cannot round-trip safely stay in the JSON editor. A service still has to validate its input. The screenshot shows a Hatch service returning HTTP 202. The independent browser test uses a stub that returns HTTP 201.

## Explore a large contract

Press `/` outside a text field or use `Ctrl+K` or `⌘K` to search. Enter several words in any order. The HTTP explorer matches the method, path, tags, operation ID, summary, description, parameter names and published topic. The event explorer matches channels, messages, handlers and linked HTTP operation IDs. Narrow results by HTTP method or event action. Use the arrow keys to move through results, Enter to open one and Escape to clear both filters. Selecting a result never submits a request.

For example, type `orders post` to find order submissions. On a phone you can also use the endpoint picker. Send a request to compare the status, elapsed time and response size. Switch between **Formatted** and **Raw** to inspect whitespace. Formatting preserves the original numeric digits. The explorer formats JSON up to 128 KiB. Larger bodies display as text. If a body exceeds 1 MiB, the explorer cancels that read and shows a size warning instead of the body.

**Recent requests** holds up to twelve route templates, HTTP statuses and timings in this page. Reopening an entry loads the operation's form without replaying it. Entered values, request and response bodies, headers and keys stay out of the list. Use **Clear history** to empty it. Leaving the page also clears the list.

### Export a client example

Expand **Copy a client example** and choose a language. Copy the code or save a file for an existing service. Templates replace parameter values and the body with placeholders. URL placeholders appear percent-encoded. Replace them before running the code. A bearer-protected route reads `API_TOKEN` from the environment, or `HATCH_API_TOKEN` in a Hatch service.

To include the current inputs, review the form for personal or confidential data, then select **Include request data** immediately before a copy or download. The example will contain the actual path values, query, non-authentication headers, idempotency key and JSON. This permission resets after each export, edit or route change. The exporter checks common sensitive field names and looks for the entered bearer token. Custom names and encoded data can escape these checks. Review all values before sharing a file.

| Client | Run the downloaded file | What you need |
| --- | --- | --- |
| Go | `go run request.go` | Go standard library |
| curl | `sh request.sh` | curl in a POSIX shell |
| Node.js | `node request.mjs` | Node.js 22+ |
| Python | `python3 request.py` | Python 3 standard library |

Keep the file outside your application until you have reviewed it. Check the URL, headers and body. Exporting sends no request. Running the code calls the selected service and a write can change its data. The clients stop at redirects. Go prints the HTTP status and any `X-Request-ID` on standard error and the response body on standard output. Use the ID in Live flow if your service runs Protoflow with observation enabled.

### Follow a request

Open a publishing operation and click its **Publishes** link. **Connected channels** groups handler inputs and outputs by distance. It follows each declared branch, flags paths that return to the selected channel and shows up to five hops and 24 neighbors per direction. Select any channel to continue. A handler with several inputs links to its other input channels. Nested payload fields expand to four levels with an 80-field preview per message. Open **Payload schema** for the declaration. Shared messages link to other channels using the same local reference.

A message with Hatch operation metadata links back to the listed HTTP operations. If Hatch supplies a compatible example, **Copy command** copies a local `hatch try` invocation. Run it in the generated project to execute that handler in isolation. Custom handler side effects still apply.

For a successful POST that declares `x-hatch-receipt: true`, a matching local `Location` and an eligible GET enable **Open receipt**. Click it to check the record ID and compare `correlation_id` against the original submission ID. The explorer can issue up to seven GETs per attempt, including the first read, with a 35-second overall deadline. HTTP 202 signals a pending result. A GET operation that declares 202 treats a 404 as a missing record. Older receipt endpoints use 404 while a worker creates the record, so the explorer retries those reads. If the receipt is still pending, send the same GET again. The explorer keeps the comparison and never automatically replays the POST.

In a Hatch project with Protoflow operations, combine `info.WithHatchExplorer(name)` with `info.WithHatchTrace()`. Choose **Copy trace command** after an accepted publishing request or a matched receipt. Run the displayed `hatch trace` command inside the service directory. It uses the original submission ID even on a replay. The browser needs no dashboard credentials. The service must propagate that ID to the worker. The trace depends on retained events. In-memory history disappears on restart. A busy service can also push a request outside the recent event window.

### Follow the request in your local dashboard

If your service runs a Protoflow dashboard with [request links](https://github.com/DrBlury/protoflow/blob/main/docs/operations.md#open-a-request-from-another-tool), replace `WithHatchTrace` with `WithHatchLiveFlow`. Pass the configured API and dashboard ports after resolving any local overrides.

```go
info.NewInfoHandler(
    info.WithHatchExplorer("parcel"),
    info.WithHatchLiveFlow(apiPort, dashboardPort),
    info.WithSwaggerProvider(document),
).Register(mux)
```

After a successful publish, **Open Live flow** opens a new tab for the original submission. Check the service name before pasting its separate read key into Protoflow. A matched receipt and a verified replay point to that same submission. The explorer never fetches dashboard data and never sends the API bearer to the dashboard.

The link requires a direct HTTP visit to `127.0.0.1`, `localhost` or `[::1]` at the configured API port, and a distinct dashboard port on the same host. Use it when both listeners belong to this local service. A short public ID goes in `/#stream/<id>`. Use 1–31 ASCII letters, digits, dots, underscores or hyphens, beginning with a letter or digit. The link can appear in history. Keep IDs free of secrets. Use the command for remote services, port forwarding or longer IDs.

Choose **Originating event** on the receipt to open the topic the original POST published. Editing the record ID, resetting the form or choosing another route cancels polling and clears the link to the submission.

These optional Hatch extensions connect HTTP routes and event channels in the bundled viewers. Basic browsing works without them.

| Document | Extension | Meaning |
| --- | --- | --- |
| OpenAPI operation | `x-hatch-publish` | Topic name shown next to the HTTP route |
| OpenAPI POST operation | `x-hatch-receipt` | Enable bounded GET retries and receipt verification |
| OpenAPI POST operation | `x-hatch-receipt-path` | Declare a receipt GET path when it differs from the submission path plus `/{id}` |
| AsyncAPI receive operation | `x-hatch-forward` | Address of the next channel |
| AsyncAPI receive operation | `x-hatch-forwards` | Ordered list of output addresses. A nonempty list takes precedence over the single address. |
| AsyncAPI receive operation | `x-hatch-handler` | Handler name shared by related input channels |
| AsyncAPI message | `x-hatch-operation-id` or `x-hatch-operation-ids` | Link to one or more originating HTTP operations |

For an ingress under `/dispatch`, set `info.WithBaseURL("/dispatch")` and strip that prefix before requests reach the mux. `WithBaseURL` changes viewer links only. `info.OpenAPISpecURL("/dispatch")` returns `/dispatch/info/openapi.json`, and `info.AsyncAPISpecURL` resolves the event contract the same way.

### Retry a command

For a route such as `POST /warehouses/{scope}/commands`, add these fields to the OpenAPI operation. Declare `scope` on the path item and define `GET /operations/{id}` with one required string path parameter named `id`.

```yaml
x-hatch-publish: inventory.commands
x-hatch-receipt: true
x-hatch-receipt-path: /operations/{id}
parameters:
  - name: Idempotency-Key
    in: header
    required: true
    schema: {type: string, pattern: '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'}
```

The explorer generates an editable key for the required header on a fresh visit. After a timeout, retry with the **same key, scope and body**. **Stop waiting** cancels the browser's wait. The service may already have accepted the command. Reset restores the example fields and retains the current key. To copy the selected key with a client example, choose **Include request data** first.

Keep a private copy of the key if you may need it later. Leaving the page clears it. When you reload or return using browser history, the previous command's key stays blank, including after Reset. Re-enter the original key to retry. Choose **New key** only for a separate command.

Your service must store the result for each key and reject reuse with different input. A new command returns 202 and a local `Location` such as `/operations/job-7`. The explorer extracts only the ID and builds a same-origin GET from the declared path. The GET path must have a fixed prefix ending in `/{id}`, one path parameter named `id`, no other required parameters and no request body. Use a simple ID containing only letters, digits, dot, underscore, tilde or hyphen. The GET must be public or use the same bearer access as the POST. An absolute URL, query string or unrelated location cannot trigger a follow-up.

Give each HTTP request a fresh `X-Request-ID`. Return the first request ID as `Hatch-Submission-ID` on both submission and replay. For this operation example, return 200 on replay with `Idempotency-Replayed: true` and the saved operation state. Other services can acknowledge a duplicate with 202 while work remains pending. The explorer cannot verify a replay without its original submission ID. A receipt can return 202 while pending, then 200 with `id`, `correlation_id` and `state` set to `applied` or `rejected`. A rejected command stays visible as an error even when the HTTP read succeeds.

## Decide how to serve documentation

- Both providers must return a UTF-8 JSON object. Convert YAML before serving and validate the actual contract during startup or CI. The JSON endpoints preserve the provider’s bytes and support conditional GET with `ETag` and `If-None-Match`.
- The offline viewers use embedded CSS and JavaScript. They fetch documents from the same origin and resolve local references. Bundle external `$ref` targets before returning JSON. An offline viewer still needs the running service.
- The request explorer reads OpenAPI 3 documents and requires unique operation IDs when supplied. It supports GET, HEAD, POST, PUT, PATCH, DELETE and OPTIONS. It sends same-origin requests beneath the configured prefix, ignores document server overrides, declines redirects and asks for confirmation before deletion.
- Use `application/json` for bodies. GET and HEAD cannot send one. Each path, query or header parameter gets one text input. A path parameter must fit one segment. Use another client for cookies, multipart, repeated query keys or advanced serialization. **Open record** follows a local record ID only when the contract declares an eligible GET.
- Declare bearer authentication with an HTTP `bearer` security scheme. Use `security: []` on public operations. The explorer keeps the bearer token in the current page and substitutes `$API_TOKEN` or `$HATCH_API_TOKEN` in curl commands. Use sample request data when copying commands. Other security schemes need a separate client.
- The default Stoplight and AsyncAPI React viewers fetch third-party assets. `WithUIType` also supports `UIScalar`, `UISwaggerUI` and `UIRedoc`. To supply your own HTML, use `WithOpenAPITemplate` or `WithAsyncAPITemplate` with an `html/template`. Apply the chosen viewer option last.

## Troubleshoot

A failed check returns `503 application/problem+json`. A missing provider on a manually mounted JSON handler, invalid document, or template execution failure returns `500`. Default responses hide private causes. To collect internal diagnostics, pass a responder configured with `responder.WithErrorReporter` through `info.WithInfoResponder`. Filter sensitive values before recording any error.

Run `go test -race ./info ./probe` to check route registration, cancellation, conditional requests, view rendering and safe failures. The [browser checks](../CONTRIBUTING.md) also exercise [large catalogs](../tests/browser/catalog.js), filtered deep links, cyclic event graphs, export consent, history privacy and interrupted receipt reads. The offline OpenAPI viewer derives from the [MIT-licensed Hatch explorer](assets/HATCH-LICENSE.txt).
