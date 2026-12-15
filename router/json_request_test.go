package router_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drblury/apiweaver/router"
	"github.com/getkin/kin-openapi/openapi3"
)

// Accept arbitrary JSON values so the schema itself cannot hide a failure
// to detect an ambiguous document. Also allow an opaque non-JSON body.
func documentSpec(t *testing.T) *openapi3.T {
	t.Helper()
	spec := serviceSpec(t)
	spec.Security = nil
	body := spec.Paths.Value("/projects").Post.RequestBody.Value
	body.Content = openapi3.Content{
		"application/json":             {Schema: &openapi3.SchemaRef{Value: openapi3.NewSchema()}},
		"application/merge-patch+json": {Schema: &openapi3.SchemaRef{Value: openapi3.NewSchema()}},
		"text/plain":                   {Schema: &openapi3.SchemaRef{Value: openapi3.NewStringSchema()}},
	}
	if err := spec.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	return spec
}

func TestAmbiguousJSON(t *testing.T) {
	var logs bytes.Buffer
	reached := false
	app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusNoContent)
	})
	h := router.New(app, router.WithSwagger(documentSpec(t)), router.WithLogger(slog.New(slog.NewTextHandler(&logs, nil))))
	for _, tc := range []struct{ name, body, media string }{
		{"same value", `{"quantity":1,"quantity":1}`, "application/json"},
		{"escaped ASCII", `{"amount_cents":100,"\u0061mount_cents":500}`, "application/json; charset=utf-8"},
		{"escaped Unicode", `{"🍒":1,"\ud83c\udf52":2}`, "application/json"},
		{"escaped slash", `{"a/b":true,"a\/b":false}`, "application/json"},
		{"escaped delimiters", `{"a\":{\\}":0,"a\u0022:{\u005c}":1}`, "application/json"},
		{"whitespace before colon", `{"x"  : true, "x" : false}`, "application/json"},
		{"empty key", `{"":false,"":null}`, "application/json"},
		{"nested array", `[{"items":[{"sku":"private","sku":"new"}]}]`, "application/json"},
		{"nested object", `{"nested":{"private":1,"private":2}}`, "application/merge-patch+json"},
		{"container values", `{"items":[{"name":"a"}],"items":{"b":1}}`, "application/json"},
		{"malformed parameters", `{"a":1,"a":2}`, "application/json; broken"},
		{"malformed media only", exampleBody, "application/json; broken"},
		{"invalid UTF-8", "{\"name\":\"\xff\"}", "application/json"},
		{"malformed", `{"key":}`, "application/json"},
		{"trailing", `{"key":3}[]`, "application/json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reached = false
			w := perform(h, "POST", "/projects", tc.body, http.Header{"Content-Type": {tc.media}})
			if reached {
				t.Fatal("request reached the application")
			}
			checkProblem(t, w, http.StatusBadRequest)
			if strings.Contains(w.Body.String(), "private") || strings.Contains(logs.String(), "private") {
				t.Fatal("private JSON member or value was disclosed")
			}
		})
	}
}

func echoBody(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(w, r.Body); err != nil {
			t.Error(err)
		}
	}
}

func TestJSONPreservesValidDocuments(t *testing.T) {
	validated := router.New(echoBody(t), router.WithSwagger(documentSpec(t)))
	unvalidated := router.New(echoBody(t))
	for _, tc := range []struct {
		name, body, media string
		handler           http.Handler
	}{
		{"separate scopes", `{"name":"outer","items":[{"name":"a"},{"name":"b"}],"nested":{"name":"c"}}`, "application/json", validated},
		{"escaped text", `{"text":"{\"x\":1,\"x\":2}","x":{},"X":[],"":true}`, "application/json", validated},
		{"quoted names", `{"\\":"\\","\":{[]":"}","a:b":1,"a\\b":2}`, "application/json", validated},
		{"nested arrays", strings.Repeat("[", 512) + exampleBody + strings.Repeat("]", 512), "application/json", validated},
		{"array", `[1,2,[],true,false,{"k":0},{"k":0}]`, "application/merge-patch+json", validated},
		{"preserve whitespace", " \n {\"n\":9007199254740993} \r\n", "application/json", validated},
		{"scalar", `"a string"`, "application/json", validated},
		{"opaque text", `{"a":0,"a":1}`, "text/plain", validated},
		{"generic handler", `{"a":0,"a":1}`, "application/json", unvalidated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := perform(tc.handler, "POST", "/projects", tc.body, http.Header{"Content-Type": {tc.media}})
			if w.Code != http.StatusOK || w.Body.String() != tc.body {
				t.Fatalf("status %d or body changed", w.Code)
			}
		})
	}
}

func TestValidationReplaysOnlyTheCheckedBody(t *testing.T) {
	h := router.New(echoBody(t), router.WithSwagger(documentSpec(t)))
	req := httptest.NewRequest(http.MethodPost, "/projects", strings.NewReader(exampleBody))
	req.Header.Set("Content-Type", "application/json")
	// An upstream middleware may have replaced Body but retained GetBody.
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(`{"name":"private","name":"stale"}`)), nil
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != exampleBody {
		t.Fatal("application did not receive the validated JSON body")
	}
}

func TestRepeatedRequestContentType(t *testing.T) {
	h := router.New(echoBody(t), router.WithSwagger(documentSpec(t)))
	for _, headers := range [][]string{{"application/json", "text/plain"}, {"text/plain", "application/json"}} {
		w := perform(h, "POST", "/projects", exampleBody, http.Header{"Content-Type": headers})
		checkProblem(t, w, http.StatusBadRequest)
	}
}

func TestJSONChecksOriginalBeforeSchemaDefaults(t *testing.T) {
	spec := serviceSpec(t)
	spec.Security = nil
	schema := spec.Paths.Value("/projects").Post.RequestBody.Value.Content.Get("application/json").Schema.Value
	schema.Properties["color"] = &openapi3.SchemaRef{Value: openapi3.NewStringSchema().WithDefault("red")}
	h := router.New(echoBody(t), router.WithSwagger(spec))
	header := http.Header{"Content-Type": {"application/json"}}
	w := perform(h, "POST", "/projects", `{"name":"first","name":"second"}`, header)
	checkProblem(t, w, http.StatusBadRequest)
	w = perform(h, "POST", "/projects", exampleBody, header)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"color":"red","name":"test"}` {
		t.Fatal("expected the application to receive the schema default")
	}
}
