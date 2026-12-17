# Readiness checks

[APIWeaver](../README.md) · [Service endpoints](../info/README.md) · [Executable examples](probe_test.go)

Use `/healthz` to answer whether the process can keep running. Use `/readyz` to decide whether to send it work. A database outage should normally remove a replica from service without triggering a restart loop.

## Compose checks

```go
package service

import (
    "context"
    "database/sql"
    "net/http"
    "time"

    "github.com/drblury/apiweaver/info"
    "github.com/drblury/apiweaver/probe"
)

func Checks(db *sql.DB, ready func(context.Context) error, inventoryURL string) *info.InfoHandler {
    dependencies := probe.Parallel(
        probe.NewDBPingProbe("receipts", db),
        probe.NewHTTPProbe("inventory", http.MethodGet, inventoryURL, nil,
            probe.WithHTTPReadyStatus()),
    )
    return info.NewInfoHandler(
        info.WithProbeTimeout(1500*time.Millisecond),
        info.WithReadinessChecks(probe.NewPingProbe("events", ready), dependencies),
    )
}
```

Pass a full URL ending in `/readyz`. This example checks the event service first, then checks the database and inventory service concurrently. Mount the result with `h.Register(mux)`. In a [Hatch](https://github.com/DrBlury/hatch) service with infrastructure endpoints, `info.WithReadinessChecks(logic.Ready)` checks [Protoflow](https://github.com/DrBlury/protoflow), the receipt store and any configured key-value store. Shared PostgreSQL services also check that the queue database accepts writes. Add only additional dependencies that must be available to accept work.

| Dependency | Adapter |
| --- | --- |
| Protoflow service | `probe.NewPingProbe("events", service.Ready)` |
| Key-value client with `Ping(context.Context) error` | `probe.NewPingProbe("kv", store.Ping)` |
| SQL database with `PingContext` | `probe.NewDBPingProbe("receipts", db)` |
| MongoDB Go driver v1 | `probe.NewMongoPingProbe(client, nil)` uses primary read preference |
| HTTP service | `probe.NewHTTPProbe("inventory", http.MethodGet, url, nil)` accepts 2xx |

## Keep checks bounded

- `WithReadinessChecks` and `WithLivenessChecks` replace the corresponding list. Checks run in order, skip nil entries and stop on failure. An empty list passes for an active request.
- Each endpoint shares one time budget across its checks. The default is two seconds. A shorter request deadline wins. Set the budget below the timeout used by the process making the health request.
- `Parallel` cancels sibling checks on the first failure. Construct the group once and reuse it. Each registered check allows one active callback at a time. If a driver ignores cancellation, the request can time out while the callback still holds its slot. Subsequent requests wait for that slot within their own budget. Set driver timeouts and pass the supplied context through all I/O.
- Standalone checks take a context. Supply a deadline with `context.WithTimeout` and defer its cancellation. For a standalone callback that might ignore cancellation, wrap it in `probe.Parallel(check)` before reuse.
- The `/healthz` and `/readyz` handlers return `503` when a registered check fails. The separate `/info/status` endpoint runs no checks. Use `errors.Is` to distinguish `context.Canceled`, `context.DeadlineExceeded` and `probe.ErrPanic` in a private error reporter. Keep credentials, connection strings and tokens out of diagnostics.

## Check another HTTP service

The default HTTP client has a two-second timeout and stops at redirects. A login redirect therefore fails the default 2xx check. Supplying your own client preserves its redirect and timeout policies. Choose a trusted dependency URL at startup.

`WithHTTPReadyStatus()` additionally decodes the JSON response and requires a `status` value of `"ready"`. Extra fields are allowed. It consumes up to 4 KiB plus one byte to detect oversized responses and rejects trailing documents. Place it after any header-only validators. Use `WithHTTPAllowedStatuses(http.StatusOK)` to require exactly 200.

The helper closes response bodies and drains at most 64 KiB after successful validation. Use `WithHTTPDrainResponseBody(false)` to skip draining for streaming endpoints. Prefer a small readiness route that never calls back into your own service.

Run `go test -race ./probe ./info`. The tests use local HTTP servers and a simulated clock to check failure, cancellation and recovery without requiring a live database or broker.
