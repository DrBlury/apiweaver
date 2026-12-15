package probe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// Func represents a health check that returns an error when the resource is unavailable.
type Func func(ctx context.Context) error

// PingFunc represents a health check that returns an error when the resource is unavailable.
type PingFunc func(ctx context.Context) error

// DBPinger captures the subset of *sql.DB used for readiness checks.
type DBPinger interface {
	PingContext(ctx context.Context) error
}

// HTTPDoer represents the subset of *http.Client required by the HTTP probe helper.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// NewPingProbe wraps a PingFunc with standardised error handling suitable for InfoHandler probes.
func NewPingProbe(name string, fn PingFunc) Func {
	return func(ctx context.Context) error {
		if fn == nil {
			return nilComponentError(name, "ping function")
		}
		ctx = contextOrBackground(ctx)
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := fn(ctx); err != nil {
			return fmt.Errorf("%s probe failed: %w", name, err)
		}
		return ctx.Err()
	}
}

// MongoPinger captures the subset of the MongoDB client used for readiness checks.
type MongoPinger interface {
	Ping(ctx context.Context, rp *readpref.ReadPref) error
}

// NewMongoPingProbe creates a Func that pings MongoDB using the provided client.
// If readPref is nil it defaults to readpref.Primary.
func NewMongoPingProbe(client MongoPinger, readPref *readpref.ReadPref) Func {
	if client == nil {
		return func(context.Context) error { return errors.New("mongo probe: client is nil") }
	}
	if readPref == nil {
		readPref = readpref.Primary()
	}
	return NewPingProbe("mongo", func(ctx context.Context) error {
		return client.Ping(ctx, readPref)
	})
}

// NewDBPingProbe creates a Func that pings databases such as PostgreSQL using the provided client.
func NewDBPingProbe(name string, db DBPinger) Func {
	if db == nil {
		return func(context.Context) error { return nilComponentError(name, "db client") }
	}
	return NewPingProbe(name, db.PingContext)
}

// NewHTTPProbe creates a Func that performs an HTTP request against the supplied endpoint.
// The probe accepts 2xx by default. A nil client uses a two-second timeout and
// does not follow redirects. Custom clients retain their own policies.
func NewHTTPProbe(name, method, target string, client HTTPDoer, opts ...HTTPProbeOption) Func {
	cfg := buildHTTPProbeConfig(client, opts...)
	trimmedTarget := strings.TrimSpace(target)
	verb := strings.ToUpper(strings.TrimSpace(method))
	if verb == "" {
		verb = http.MethodGet
	}
	return func(ctx context.Context) error {
		if trimmedTarget == "" {
			return fmt.Errorf("%s probe: target URL is required", name)
		}

		ctx = contextOrBackground(ctx)
		if err := ctx.Err(); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, verb, trimmedTarget, nil)
		if err != nil {
			return fmt.Errorf("%s probe: failed to build request: %w", name, err)
		}

		if err := cfg.applyMutators(req); err != nil {
			return fmt.Errorf("%s probe: request mutation failed: %w", name, err)
		}

		resp, err := cfg.client.Do(req)
		if err != nil {
			return fmt.Errorf("%s probe request failed: %w", name, err)
		}
		if resp == nil || resp.Body == nil {
			return fmt.Errorf("%s probe: missing HTTP response or body", name)
		}
		defer resp.Body.Close()
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := cfg.validateResponse(resp); err != nil {
			return fmt.Errorf("%s probe: %w", name, err)
		}

		if cfg.drainResponse {
			if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10)); err != nil {
				return fmt.Errorf("%s probe: failed to drain response body: %w", name, err)
			}
		}
		return ctx.Err()
	}
}
