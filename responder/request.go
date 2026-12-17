package responder

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

// DefaultMaxBodyBytes limits JSON decoding to one MiB by default.
const DefaultMaxBodyBytes int64 = 1 << 20

// WithMaxBodyBytes sets the JSON request limit. Use zero only when an
// upstream component already bounds the body. Negative values are ignored.
func WithMaxBodyBytes(limit int64) ResponderOption {
	return func(r *Responder) {
		if limit >= 0 {
			r.bodyLimit = limit
		}
	}
}

// WithStrictJSON requires a JSON media type and rejects unknown object
// fields when decoding a struct. All modes require a single JSON document.
func WithStrictJSON() ResponderOption {
	return func(r *Responder) { r.strictJSON = true }
}

// ReadRequestBody parses one JSON value. By default invalid requests return
// 400, 413 or 415 and an invalid decode destination returns 500. Only use the
// destination if this method returns true.
func (r *Responder) ReadRequestBody(w http.ResponseWriter, req *http.Request, v any) bool {
	if err := r.decodeRequestBody(w, req, v); err != nil {
		r.HandleErrors(w, req, err)
		return false
	}
	return true
}

func (r *Responder) decodeRequestBody(w http.ResponseWriter, req *http.Request, v any) error {
	if req == nil || req.Body == nil || req.Body == http.NoBody {
		return PublicError(http.StatusBadRequest, "A JSON request body is required.", io.EOF)
	}
	if r.strictJSON && !IsJSON(req.Header.Get("Content-Type")) {
		return PublicError(http.StatusUnsupportedMediaType, "Use an application/json or application/*+json content type.", nil)
	}
	if r.bodyLimit > 0 {
		if req.ContentLength > r.bodyLimit {
			return tooLarge(&http.MaxBytesError{Limit: r.bodyLimit})
		}
		req.Body = http.MaxBytesReader(w, req.Body, r.bodyLimit)
	}
	dec := json.NewDecoder(req.Body)
	if r.strictJSON {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(v); err != nil {
		return decodeError(err)
	}
	// Read trailing whitespace as well, so chunked requests cannot bypass
	// the size limit by appending bytes after a valid first object.
	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return decodeError(err)
		}
		return PublicError(http.StatusBadRequest, "Expected one JSON document.", nil)
	}
	return nil
}

// IsJSON recognizes application/json and structured JSON suffixes with
// optional media type parameters.
func IsJSON(value string) bool {
	media, _, err := mime.ParseMediaType(value)
	return err == nil && (media == "application/json" || strings.HasPrefix(media, "application/") && strings.HasSuffix(media, "+json"))
}

func tooLarge(err error) error {
	return PublicError(http.StatusRequestEntityTooLarge, "The request body exceeds the configured limit.", err)
}

func decodeError(err error) error {
	var tooBig *http.MaxBytesError
	var target *json.InvalidUnmarshalError
	switch {
	case errors.As(err, &tooBig):
		return tooLarge(err)
	case errors.As(err, &target):
		return PublicError(http.StatusInternalServerError, "", err)
	case errors.Is(err, io.EOF):
		return PublicError(http.StatusBadRequest, "A JSON request body is required.", err)
	default:
		return PublicError(http.StatusBadRequest, "Invalid JSON for this request.", err)
	}
}

func requestInstance(req *http.Request) string {
	if req == nil || req.URL == nil {
		return ""
	}
	return req.URL.EscapedPath()
}
func requestContext(req *http.Request) context.Context {
	if req == nil {
		return context.Background()
	}
	return req.Context()
}
