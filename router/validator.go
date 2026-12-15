package router

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/drblury/apiweaver/jsonutil"
	"github.com/drblury/apiweaver/responder"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

func limitBody(limit int64, resp *responder.Responder) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > limit {
				resp.HandleErrors(w, r, validationError(&http.MaxBytesError{Limit: limit}))
				return
			}
			if r.Body != nil && r.Body != http.NoBody {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// A public server URL is documentation, not the address of a listener behind
// a proxy. Never edit the original document used for the API explorer.
func routingSpec(spec *openapi3.T) (*openapi3.T, error) {
	if spec.Paths == nil {
		return nil, errors.New("router: missing OpenAPI paths")
	}
	doc := *spec
	doc.Servers = nil
	doc.Paths = openapi3.NewPaths()
	for path, item := range spec.Paths.Map() {
		if item == nil || !strings.HasPrefix(path, "/") {
			return nil, fmt.Errorf("router: invalid OpenAPI path %q", path)
		}
		// Gorilla accepts inline regexes including capturing groups that panic
		// during route creation. OpenAPI describes constraints on the parameter.
		for _, part := range strings.Split(path, "{")[1:] {
			name, _, ok := strings.Cut(part, "}")
			if !ok || name == "" || strings.ContainsAny(name, ":/") {
				return nil, fmt.Errorf("router: invalid OpenAPI path parameter in %q", path)
			}
		}
		copyItem := *item
		copyItem.Servers = nil
		doc.Paths.Set(path, &copyItem)
	}
	return &doc, nil
}

func (o *options) validator() (Middleware, error) {
	doc, err := routingSpec(o.swagger)
	if err != nil {
		return nil, err
	}
	routes, err := gorillamux.NewRouter(doc)
	if err != nil {
		return nil, fmt.Errorf("router: OpenAPI routes: %w", err)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if err := o.validateRequest(req, routes); err != nil {
				o.problems.HandleErrors(w, req, validationError(err))
				return
			}
			next.ServeHTTP(w, req)
		})
	}, nil
}

func (o *options) validateRequest(r *http.Request, routes routers.Router) error {
	route, vars, err := routes.FindRoute(r)
	if r.Method == http.MethodHead && errors.Is(err, routers.ErrMethodNotAllowed) {
		// Match net/http's GET fallback without rewriting the actual request.
		get := r.Clone(r.Context())
		get.Method = http.MethodGet
		route, vars, err = routes.FindRoute(get)
	}
	if err != nil {
		return err
	}
	if route.Operation == nil {
		return routers.ErrMethodNotAllowed
	}
	input := &openapi3filter.RequestValidationInput{
		Request: r, PathParams: vars, Route: route,
		Options: &openapi3filter.Options{AuthenticationFunc: o.checkAuthentication},
	}
	return validateDocument(input)
}

func validateDocument(input *openapi3filter.RequestValidationInput) error {
	r := input.Request
	hasBody := input.Route.Operation.RequestBody != nil && r.Body != nil && r.Body != http.NoBody
	contentType := r.Header.Get("Content-Type")
	mediaType, _, _ := strings.Cut(contentType, ";")
	// kin-openapi reads only the first value and can apply schema defaults.
	// Check the original bytes before any duplicate names or trailing data vanish.
	var data bytes.Buffer
	if hasBody && responder.IsJSON(mediaType) {
		// Restore from the checked bytes even if an upstream middleware
		// replaced Body but retained an older GetBody.
		r.GetBody = nil
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.TeeReader(r.Body, &data), r.Body}
	}
	if err := openapi3filter.ValidateRequest(r.Context(), input); err != nil {
		return err
	}
	if hasBody && len(r.Header.Values("Content-Type")) > 1 {
		return errors.New("expected one request content type")
	}
	if data.Len() > 0 && (!responder.IsJSON(contentType) || !jsonutil.ValidDocument(data.Bytes())) {
		return errors.New("expected one JSON document with distinct object members")
	}
	return nil
}

func validationError(err error) error {
	var limit *http.MaxBytesError
	var security *openapi3filter.SecurityRequirementsError
	var bad *openapi3filter.RequestError
	switch {
	case errors.As(err, &limit):
		return responder.PublicError(http.StatusRequestEntityTooLarge, "The request body exceeds the configured limit.", err)
	case errors.Is(err, routers.ErrMethodNotAllowed):
		return responder.PublicError(http.StatusMethodNotAllowed, "", err)
	case errors.Is(err, routers.ErrPathNotFound):
		return responder.PublicError(http.StatusNotFound, "", err)
	case errors.As(err, &security):
		return responder.PublicError(http.StatusUnauthorized, "Authentication is required for this operation.", err)
	case errors.As(err, &bad):
		if bad.Parameter != nil {
			detail := fmt.Sprintf("Check the %s parameter %q.", bad.Parameter.In, bad.Parameter.Name)
			return responder.PublicError(http.StatusBadRequest, detail, err)
		}
		if body := bad.RequestBody; body != nil && len(body.Content) > 0 {
			if ct := bad.Input.Request.Header.Get("Content-Type"); ct != "" && body.Content.Get(ct) == nil {
				return responder.PublicError(http.StatusUnsupportedMediaType, "Use a media type listed for this operation.", err)
			}
		}
	}
	return responder.PublicError(http.StatusBadRequest, "The request does not match the API definition.", err)
}
