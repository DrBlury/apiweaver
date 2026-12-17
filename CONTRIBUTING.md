# Developing APIWeaver

Start by running `go run ./examples/quotes`. The example uses the same public APIs as an application, so it is a useful place to reproduce an integration issue. The [walkthrough](README.md#run-the-example) includes the exact HTTP request and expected total.

Compare the [v1 features and limits](docs/FEATURES.md) with the [planned additions and tests](ROADMAP.md) before picking a change. For client-visible changes, compile an existing caller against the previous tag and the proposed version. Keep v1 package paths, exported signatures and documented defaults compatible.

## Local checks

Use Go 1.25.4 or later. Run `task check` with [Task](https://taskfile.dev/) or use the underlying checks directly.

```sh
gofmt -l .
go mod tidy -diff
go mod verify
go vet ./...
go test -race -count=1 -timeout=5m -cover ./...
go build -mod=readonly ./...
```

Formatting should print no paths. The race detector requires a supported platform and C toolchain. The Linux CI jobs exercise Go 1.25.4, 1.26 and 1.27 with race detection. macOS and Windows run the portable suite.

Run `task lint` for golangci-lint v2.11.3. The task defaults to Go 1.26.12. Override `LINT_TOOLCHAIN` to select a different 1.26 patch. It reuses a matching linter built with Go 1.26 or runs the pinned version through `go run`. The [CI installer](.github/actions/run-golangci-lint/action.yml) uses the workflow’s Go 1.26.x toolchain and retries selected transient download failures up to twice. Checksum mismatches and lint findings fail the job.

## Where to make a change

| If you are changing | Start with | Verify |
| --- | --- | --- |
| Request validation or auth | [router](router/README.md) | `go test -race ./router -run 'Service\|Spec\|Bearer\|CORS'` |
| HTTP errors or decoding | [responder](responder/README.md) | `go test -race ./responder` |
| Health and documents | [info](info/README.md) and [probe](probe/README.md) | `go test -race ./info ./probe` |
| A complete API flow | [examples/quotes](examples/quotes) | `go test -race -count=1 ./examples/quotes` |

1. Start with a failing request. Use `httptest` for status, header and body assertions. Use a listener on `127.0.0.1:0` when actual transport behavior matters. Close clients and wait for server shutdown.
2. Keep public options additive. Preserve the separation between logged-in application routes, public probes and documentation. Return configuration errors from `TryNew` at startup.
3. Exercise nominal, rejected, oversized and canceled requests. Check that the body is available after validation, that request IDs agree across layers and that a failed response omits private causes. Avoid real credentials and user-provided data in fixtures.
4. Keep handlers and providers safe to call concurrently. Treat published specs as immutable. Wire deadlines through `context.Context` and honor them in dependency checks.
5. Update the package guide and executable example together. Explain changes to defaults in the upgrade notes. Keep database, broker and generator dependencies outside the router and responder packages.

## Test the browser

The optional Node 22+ and Playwright suite launches the real quote service on an ephemeral port. It checks success, a validation problem, matching request IDs, form reset, narrow screens and the absence of external requests. It verifies all four client downloads. On macOS and Linux, install Python 3, curl and a POSIX shell alongside Go and Node. Desktop Chromium runs the four files against the local quote fixture. Keep that execution limited to this controlled example. From `tests/browser` run the following commands.

```sh
npm ci --ignore-scripts
npx playwright install chromium firefox webkit
APIWEAVER_TEST_BROWSER=chromium,firefox,webkit npm test
```

Keep the normal login home on macOS. The runner skips WebKit if the home or default user keychain is unavailable. Use isolated browser contexts for each case. Update both the lockfile and the pinned image in [CI](.github/workflows/ci.yml) when changing Playwright.

For a first-use change, test an API you defined yourself as well as a bundled example. The [repair intake case](tests/browser/fields.js) exercises optional fields, exact JSON, two public readiness checks and an explicit write. Ensure navigating, editing and switching editors make no business requests. Check 320 px layouts, keyboard operation and the empty response state.

The browser fixture also serves both explorers under `/shop`. Playwright simulates the command responses and delivery delays. When changing the receipt flow, verify the number of POSTs, key reuse after failures, pending GET retries, replayed submission IDs, business rejections and the return link to the publishing operation. Keep tests independent of real credentials, queues and storage.

When changing the handoff to Protoflow, enable `info.WithHatchTrace()` alongside the Hatch explorer. The copy action must use the **original** submission ID on a replay and on a matched receipt. Check the missing ID case, a different GET request ID, a rejected command and identifiers that would change the meaning of a shell command. A standalone explorer must omit the control. The browser never needs the operator credential.

## Check the generated service

A local Go workspace lets you exercise an unpublished APIWeaver change without committing a filesystem reference. Start at the root of this checkout with Go 1.26 or newer and the [Hatch CLI](https://github.com/DrBlury/hatch).

```sh
apiweaver_dir="$(pwd)"
work="$(mktemp -d)"
cd "$work"
hatch init storefront --template orders --auth bearer
cd storefront
go work init . "$apiweaver_dir"
go list -m -f '{{.Dir}}' github.com/drblury/apiweaver
go test ./...
hatch setup --auto-ports
hatch dev --plain --watch=false
```

Check that `go list` prints the path to your checkout. In a second terminal in the generated `storefront` directory, submit an order and wait for its receipt.

```sh
hatch request POST /orders --wait -i \
  --data '{"sku":"clay","quantity":3,"unit_price_cents":1299}'
```

Expect a total of 3897 cents. Verify that a direct POST with missing or invalid credentials returns 401. Repeat the valid submission in the HTTP explorer with a fresh order. Open its receipt, then inspect the event channels. Check that neither viewer contacts a CDN. See the [Hatch browser suite](https://github.com/DrBlury/hatch/tree/main/tests/browser) for the generated UI and [TestCORSBeforeAuthAndValidation](router/service_test.go) for allowed and denied preflights. Keep local `go.work` files, credentials and build products out of commits.

For links from a response to a local Protoflow dashboard, cover an initial submission, replay, matching receipt, error and route change. Verify the destination against the configured loopback ports. Check that the link carries only the public submission ID in its fragment. Verify that the opened page gets no request body, credentials, referrer or opener. The [browser fixture](examples/quotes/browser_test.go) uses a second disposable listener for this check.

### Exercise the worker boundary

For changes to JSON validation or retries, repeat the setup in a new temporary directory. Replace the orders command with `hatch init storefront --scenario reconciliation`. While the service runs, use `hatch exercise --scope review-1` in a second terminal in the generated directory. Stop and restart the service in the same directory. Run `hatch exercise --check review-1` to verify the saved result without sending another payment. This checks local recovery after a clean restart. Test abrupt worker loss separately on the target transport.

For request editor changes, use [the shipping test](tests/browser/nested.js) to exercise a second contract. Check an omitted property, an explicit false, adding and removing a row, a collapsed validation error and a switch to raw JSON. Assert the exact server payload and write count. A failed conversion must preserve the editor text byte for byte.

Include a case with two `amount_cents` keys, one spelled with a JSON escape. Expect HTTP 400 before the handler, an unchanged account and an unused idempotency key. A valid submission may then use that key exactly once. A changed valid amount under the same key should return 409. See the [request tests](router/json_request_test.go) for nested objects, media types and body replay.

## Submit a patch

Use a focused `feature/` branch. Include a short reproduction, the observed result before and after the patch and the checks you ran. Call out compatibility or migration steps for downstream users. Wait for the branch workflow to finish, then update consumers to a concrete, tested module version. Tagging a release is a separate maintainer action.
