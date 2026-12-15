package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/drblury/apiweaver/responder"
	"github.com/drblury/apiweaver/router"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
)

func serviceSpec(t *testing.T) *openapi3.T {
	t.Helper()
	spec, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: 3.0.3
info: { title: Projects, version: 1.0.0 }
servers: [{url: 'https://other.invalid/v1'}]
components:
  securitySchemes:
    auth: {type: http, scheme: bearer}
security:
  - auth: []
paths:
  /readyz:
    servers: [{url: 'https://checks.invalid/v1'}]
    get:
      security: []
      responses:
        '204': {description: Ready}
  /projects:
    post:
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              required: [name]
              additionalProperties: false
              properties:
                name: {type: string, minLength: 1}
      responses:
        '204': {description: Created}
  /projects/{id}:
    get:
      parameters:
        - name: id
          in: path
          required: true
          schema: {type: integer}
      responses:
        '204': {description: Found}
`))
	if err != nil {
		t.Fatal(err)
	}
	if err = spec.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	return spec
}

const exampleToken = "fixture"
const exampleBody = `{"name":"test"}`

func perform(handler http.Handler, method, path, body string, headers http.Header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if headers != nil {
		r.Header = headers.Clone()
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func checkProblem(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	var p responder.ProblemDetails
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || p.Status != status || w.Code != status || p.TraceID == "" || p.TraceID != w.Header().Get("X-Request-ID") || strings.Contains(p.Detail, "private") {
		t.Fatalf("want problem %d, received %d %v %s", status, w.Code, w.Header(), w.Body)
	}
}

func projectHandler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("Authorization")) != 0 {
			t.Error("credential reached application")
		}
		if responder.RequestIDFromContext(r.Context()) == "" {
			t.Error("no request id")
		}
		if r.Method == "POST" {
			data, err := io.ReadAll(r.Body)
			if err != nil || string(data) != exampleBody {
				t.Errorf("original body not preserved: %q, %v", data, err)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func TestServiceBoundary(t *testing.T) {
	spec := serviceSpec(t)
	h := router.New(projectHandler(t), router.WithSwagger(spec), router.WithBodyLimit(24), router.WithBearerToken(exampleToken, "/readyz"))
	auth := "Bearer " + exampleToken
	for _, tc := range []struct {
		name, method, path, body, media, auth string
		want                                  int
	}{
		{"readiness", "GET", "/readyz", "", "", "", 204},
		{"head", "HEAD", "/readyz", "", "", "", 204},
		{"invalid method", "POST", "/readyz", "", "", auth, 405},
		{"public method protected", "POST", "/readyz", "", "", "", 401},
		{"unknown path", "GET", "/missing", "", "", auth, 404},
		{"required body", "POST", "/projects", "", "", auth, 400},
		{"unsupported media", "POST", "/projects", exampleBody, "text/html", auth, 415},
		{"invalid", "POST", "/projects", `{"name":1}`, "application/json", auth, 400},
		{"extra property", "POST", "/projects", `{"private":1}`, "application/json", auth, 400},
		{"trailing", "POST", "/projects", exampleBody + "{}", "application/json", auth, 400},
		{"known length", "POST", "/projects", strings.Repeat("x", 25), "application/json", auth, 413},
		{"invalid bearer", "POST", "/projects", exampleBody, "application/json", "bearer private", 401},
		{"valid", "POST", "/projects", exampleBody, "application/json; charset=utf-8", "bearer " + exampleToken, 204},
		{"path parameter", "GET", "/projects/private", "", "", auth, 400},
		{"get by ID", "GET", "/projects/2", "", "", auth, 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := perform(h, tc.method, tc.path, tc.body, http.Header{"Authorization": {tc.auth}, "Content-Type": {tc.media}})
			if tc.want >= 400 {
				checkProblem(t, w, tc.want)
			} else if w.Code != tc.want {
				t.Fatalf("%d: %s", w.Code, w.Body)
			}
		})
	}
	if len(spec.Servers) != 1 || len(spec.Paths.Value("/readyz").Servers) != 1 {
		t.Fatal("router mutated the original spec")
	}
}

func TestStreamingLimitAndBearer(t *testing.T) {
	h := router.New(projectHandler(t), router.WithSwagger(serviceSpec(t)), router.WithBearerToken(exampleToken), router.WithBodyLimit(16))
	r := httptest.NewRequest("POST", "/projects", strings.NewReader(exampleBody+"   "))
	r.ContentLength = -1
	r.Header.Set("Authorization", "Bearer "+exampleToken)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	checkProblem(t, w, 413)
	r.Header.Add("Authorization", "Bearer "+exampleToken)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	checkProblem(t, w, 401)
	if w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Error("missing challenge")
	}
}

func TestSpecRequiresAuthentication(t *testing.T) {
	spec := serviceSpec(t)
	without := router.New(projectHandler(t), router.WithSwagger(spec))
	checkProblem(t, perform(without, "GET", "/projects/3", "", nil), 401)
	custom := router.New(projectHandler(t), router.WithSwagger(spec),
		router.WithAuthenticationFunc(func(_ context.Context, in *openapi3filter.AuthenticationInput) error {
			if in.SecuritySchemeName == "auth" && in.RequestValidationInput.Request.Header.Get("X-Identity") == "test-user" {
				return nil
			}
			return errors.New("private upstream error")
		}))
	checkProblem(t, perform(custom, "GET", "/projects/3", "", nil), 401)
	w := perform(custom, "GET", "/projects/3", "", http.Header{"X-Identity": {"test-user"}})
	if w.Code != 204 {
		t.Fatalf("custom auth failed: %s", w.Body)
	}
}

func TestCORSBeforeAuthAndValidation(t *testing.T) {
	const origin = "http://localhost:5173"
	h := router.New(projectHandler(t), router.WithSwagger(serviceSpec(t)), router.WithBearerToken(exampleToken), router.WithConfig(router.Config{
		CORS: router.CORSConfig{
			Origins: []string{origin}, Methods: []string{"POST"}, Headers: []string{"Authorization", "Content-Type"}, ExposedHeaders: []string{"X-Request-ID", "Location"},
		},
	}))
	for _, tc := range []struct {
		origin, method, headers string
		status                  int
	}{
		{origin, "POST", "authorization, content-TYPE", 204},
		{origin, "PUT", "authorization", 403},
		{origin, "POST", "X-Unknown", 403},
		{"https://unknown.invalid", "POST", "authorization", 403},
	} {
		w := perform(h, "OPTIONS", "/projects", "", http.Header{
			"Origin": {tc.origin}, "Access-Control-Request-Method": {tc.method}, "Access-Control-Request-Headers": {tc.headers},
		})
		if w.Code != tc.status || len(w.Header().Values("Vary")) != 3 || tc.origin != origin && w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("unexpected preflight %+v, %d %v", tc, w.Code, w.Header())
		}
	}
	w := perform(h, "POST", "/projects", "", http.Header{"Origin": {origin}})
	checkProblem(t, w, 401)
	if w.Header().Get("Access-Control-Allow-Origin") != origin || w.Header().Get("Access-Control-Expose-Headers") != "X-Request-ID,Location" {
		t.Fatal("missing CORS on error")
	}
}

func TestRequestIDsAndDebugLogs(t *testing.T) {
	var buf bytes.Buffer
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := responder.RequestIDFromContext(r.Context())
		if id == "" {
			t.Error("missing ID")
		}
		w.Header().Set("Application-Id", id)
	})
	cfg := router.WithConfig(router.Config{HideHeaders: []string{"x-Mine"}})
	logger := router.WithLogger(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	normal := router.New(h, cfg, logger)
	trusted := router.New(h, cfg, logger, router.WithTrustedRequestIDs())
	for _, tc := range []struct {
		h           http.Handler
		ids         []string
		useIncoming bool
	}{
		{normal, []string{"request-26"}, false}, {trusted, []string{"request-26"}, true},
		{trusted, []string{"request-26", "request-26"}, false}, {trusted, []string{"request-26 "}, false},
	} {
		w := perform(tc.h, "GET", "/?private", "", http.Header{
			"X-Request-Id": tc.ids, "Authorization": {"private"}, "X-Mine": {"private"}, "Cookie": {"private"}, "X-Api-Key": {"private"},
		})
		headerID := w.Header().Get("X-Request-ID")
		if tc.useIncoming != (headerID == tc.ids[0]) || headerID != w.Header().Get("Application-Id") || !strings.Contains(buf.String(), headerID) {
			t.Errorf("ID mismatch %q", headerID)
		}
	}
	if strings.Contains(buf.String(), "private") {
		t.Fatalf("private data escaped: %s", &buf)
	}
}

func TestInvalidConfig(t *testing.T) {
	bad := serviceSpec(t)
	bad.Paths.Set("/bad/{id:(a)}", bad.Paths.Value("/readyz"))
	for i, opts := range [][]router.Option{
		{router.WithSwagger(bad)}, {router.WithSwagger(&openapi3.T{})},
		{router.WithBearerToken("")}, {router.WithBearerToken("no spaces")}, {router.WithBearerToken(exampleToken, "/ready/{admin}")},
		{router.WithBodyLimit(-1)},
		{router.WithAuthenticationFunc(func(_ context.Context, _ *openapi3filter.AuthenticationInput) error { return nil })},
		{router.WithBearerToken(exampleToken), router.WithMiddlewareChain(func(h http.Handler) http.Handler { return h })},
		{router.WithConfig(router.Config{CORS: router.CORSConfig{Origins: []string{"*"}, AllowCredentials: true}})},
	} {
		if _, err := router.TryNew(projectHandler(t), opts...); err == nil {
			t.Errorf("config %d succeeded", i)
		}
	}
}

func TestSharedSpecAcrossServers(t *testing.T) {
	spec := serviceSpec(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			h, err := router.TryNew(projectHandler(t), router.WithSwagger(spec), router.WithBearerToken(exampleToken))
			if err != nil {
				t.Error(err)
				return
			}
			for range 8 {
				w := perform(h, "POST", "/projects", exampleBody, http.Header{"Authorization": {"Bearer " + exampleToken}, "Content-Type": {"application/json"}})
				if w.Code != 204 {
					t.Errorf("expected 204, got %d", w.Code)
				}
				if _, err := spec.MarshalJSON(); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
}
