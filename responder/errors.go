package responder

import (
	"context"
	"errors"
	"net/http"
)

// PublicError separates a message suitable for an HTTP client from a private
// cause. HandleErrors preserves this classification through wrapping. The
// caller must ensure detail is safe to disclose.
func PublicError(status int, detail string, cause error) error {
	if !validErrorStatus(status) {
		status, detail = http.StatusInternalServerError, ""
	}
	if detail == "" {
		detail = http.StatusText(status)
	}
	return &publicError{status: status, detail: detail, cause: cause}
}

type publicError struct {
	status int
	detail string
	cause  error
}

func (e *publicError) Error() string   { return e.detail }
func (e *publicError) Unwrap() error   { return e.cause }
func validErrorStatus(status int) bool { return status >= 400 && status <= 599 }

func publicDetail(status int, err error) string {
	var public *publicError
	if errors.As(err, &public) && public.status == status {
		return public.detail
	}
	if status >= 500 {
		return http.StatusText(status)
	}
	return err.Error()
}

// WithErrorReporter observes original errors before rendering. Keep the
// reporter fast, concurrency-safe and responsible for filtering private data.
func WithErrorReporter(fn func(context.Context, int, error)) ResponderOption {
	return func(r *Responder) { r.report = fn }
}
