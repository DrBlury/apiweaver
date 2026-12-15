package responder

import (
	"context"
	"regexp"

	"github.com/oklog/ulid/v2"
)

// RequestIDHeader carries the request's correlation identifier. It is not a
// credential or a replacement for a distributed tracing span.
const RequestIDHeader = "X-Request-ID"

type requestIDKey struct{}

var safeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)

// WithRequestID attaches a bounded identifier to ctx. An empty or unsafe
// value gets a new ULID, suitable for an outgoing event's correlation ID.
func WithRequestID(ctx context.Context, id string) context.Context {
	if !safeID.MatchString(id) {
		id = ulid.Make().String()
	}
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestIDFromContext returns the request ID, or "" if none was assigned.
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func problemID(ctx context.Context) string {
	if id := RequestIDFromContext(ctx); id != "" {
		return id
	}
	return ulid.Make().String()
}
