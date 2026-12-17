package info

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/drblury/apiweaver/probe"
	"github.com/drblury/apiweaver/responder"
)

func serve(handler http.Handler, method, path string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(method, path, nil))
	return rr
}

func TestRegisterServiceEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	NewInfoHandler().Register(mux)
	for _, path := range []string{"/readyz", "/healthz", "/info/status", "/info/version"} {
		t.Run(path, func(t *testing.T) {
			rec := serve(mux, http.MethodGet, path)
			if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
				t.Errorf("unexpected service response %d %v", rec.Code, rec.Header())
			}
			if rec := serve(mux, http.MethodHead, path); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
				t.Errorf("unexpected HEAD response %d %s", rec.Code, rec.Body)
			}
			if rec := serve(mux, http.MethodPost, path); rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("unexpected POST status %d", rec.Code)
			}
		})
	}
	for _, path := range []string{"/info/openapi.json", "/info/openapi.html", "/info/asyncapi.json", "/info/asyncapi.html", "/readyz/internal"} {
		if rec := serve(mux, http.MethodGet, path); rec.Code != http.StatusNotFound {
			t.Errorf("unexpected path %s with status %d", path, rec.Code)
		}
	}
}

func TestDocumentRegistrationAndRevalidation(t *testing.T) {
	for _, kind := range []string{"openapi", "asyncapi"} {
		t.Run(kind, func(t *testing.T) {
			doc := []byte(" \n" + `{"` + kind + `":"3.0.0"}` + "\n")
			load := func() ([]byte, error) { return doc, nil }
			opt := WithSwaggerProvider(load)
			other := "/info/asyncapi.json"
			if kind == "asyncapi" {
				opt = WithAsyncAPIProvider(load)
				other = "/info/openapi.json"
			}
			mux := http.NewServeMux()
			NewInfoHandler(opt).Register(mux)
			if rec := serve(mux, http.MethodGet, other); rec.Code != http.StatusNotFound {
				t.Errorf("unexpected route %s", other)
			}
			url := "/info/" + kind
			checkDocumentHead(t, mux, url)
			get := serve(mux, http.MethodGet, url+".json")
			etag := get.Header().Get("ETag")
			if get.Code != http.StatusOK || !bytes.Equal(get.Body.Bytes(), doc) || etag == "" {
				t.Fatalf("unexpected document %d %s, ETag %q", get.Code, get.Body, etag)
			}
			req := httptest.NewRequest(http.MethodGet, url+".json", nil)
			req.Header.Set("If-None-Match", etag)
			same := httptest.NewRecorder()
			mux.ServeHTTP(same, req)
			if same.Code != http.StatusNotModified || same.Body.Len() != 0 {
				t.Fatalf("unchanged document returned %d %s", same.Code, same.Body)
			}
			doc = []byte(`{"updated":true}`)
			changed := httptest.NewRecorder()
			mux.ServeHTTP(changed, req)
			if changed.Code != http.StatusOK || changed.Header().Get("ETag") == etag || !bytes.Equal(changed.Body.Bytes(), doc) {
				t.Error("revalidation must reflect current document bytes")
			}
		})
	}
}

func checkDocumentHead(t *testing.T, mux *http.ServeMux, url string) {
	t.Helper()
	for _, ext := range []string{".json", ".html"} {
		head := serve(mux, http.MethodHead, url+ext)
		if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") == "" {
			t.Errorf("unexpected HEAD response for %s", url+ext)
		}
	}
}

func TestInvalidDocumentsReturnProblems(t *testing.T) {
	for _, value := range []string{"", "[]", "null", "asyncapi: 3.0.0", `{"private":`, "{\"x\":\"\xff\"}", `{} {}`} {
		provider := func() ([]byte, error) { return []byte(value), nil }
		h := NewInfoHandler(WithSwaggerProvider(provider), WithAsyncAPIProvider(provider))
		missing := NewInfoHandler()
		for _, fn := range []http.HandlerFunc{h.GetOpenAPIJSON, h.GetAsyncAPIJSON, missing.GetOpenAPIJSON, missing.GetAsyncAPIJSON} {
			rec := serve(fn, http.MethodGet, "/spec")
			if rec.Code != http.StatusInternalServerError || rec.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("invalid spec %q produced %d %s", value, rec.Code, rec.Body)
			}
			if problem := decodeProblemDetails(t, rec.Body.Bytes()); problem.Detail != http.StatusText(rec.Code) {
				t.Errorf("unexpected detail %s", problem.Detail)
			}
		}
	}
}

func TestOfflineAsyncAPI(t *testing.T) {
	mux := http.NewServeMux()
	NewInfoHandler(
		WithAsyncAPIProvider(func() ([]byte, error) { return []byte(`{"asyncapi":"3.0.0"}`), nil }),
		WithOfflineAsyncAPI(), WithBaseURL("/dispatch/"),
	).Register(mux)
	rec := serve(mux, http.MethodGet, "/info/asyncapi.html")
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected page response %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, snippet := range []string{`data-base="/dispatch"`, `id="filter"`, `id="channels"`, `id="messages"`, `id="appearance"`, `value="system"`, `value="light"`, `value="dark"`, "/info/asyncapi.json", "same-origin"} {
		if !strings.Contains(body, snippet) {
			t.Errorf("missing %q", snippet)
		}
	}
	for _, unsafe := range []string{"https://", "http://", "localStorage", "sessionStorage", "innerHTML", `<script src=`} {
		if strings.Contains(body, unsafe) {
			t.Errorf("unexpected %q", unsafe)
		}
	}
	if OpenAPISpecURL("/dispatch///") != "/dispatch/info/openapi.json" || AsyncAPISpecURL("/") != "/info/asyncapi.json" {
		t.Error("expected a single slash before the spec path")
	}
}

func TestReadinessDeadlineBoundsStalledCallbacks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		calls := 0
		check := func(context.Context) error {
			calls++
			<-release
			return nil
		}
		h := NewInfoHandler(WithProbeTimeout(50*time.Millisecond), WithReadinessChecks(nil, check))
		mux := http.NewServeMux()
		h.Register(mux)
		for range 3 {
			started := time.Now()
			rec := serve(mux, http.MethodGet, "/readyz")
			if rec.Code != http.StatusServiceUnavailable || time.Since(started) != 50*time.Millisecond {
				t.Errorf("readiness returned %d in %v", rec.Code, time.Since(started))
			}
			if rec := serve(mux, http.MethodGet, "/healthz"); rec.Code != http.StatusOK {
				t.Error("stalled readiness must not block liveness")
			}
		}
		synctest.Wait()
		if calls != 1 {
			t.Errorf("a stalled callback started %d times", calls)
		}
		close(release)
		synctest.Wait()
		if rec := serve(mux, http.MethodGet, "/readyz"); rec.Code != http.StatusOK {
			t.Error("ready check did not recover")
		}
	})
}

func TestReadinessFailureDiagnostics(t *testing.T) {
	const credential = "internal-credential"
	private := errors.New(credential)
	var logs bytes.Buffer
	var reported error
	r := responder.NewResponder(
		responder.WithLogger(slog.New(slog.NewTextHandler(&logs, nil))),
		responder.WithErrorReporter(func(_ context.Context, _ int, err error) { reported = err }),
	)
	for _, tc := range []struct {
		fn    ProbeFunc
		cause error
	}{
		{func(context.Context) error { return private }, private},
		{func(context.Context) error { panic(credential) }, probe.ErrPanic},
	} {
		reported = nil
		h := NewInfoHandler(WithInfoResponder(r), WithReadinessChecks(tc.fn))
		rec := serve(http.HandlerFunc(h.GetReadyz), http.MethodGet, "/readyz")
		if !errors.Is(reported, tc.cause) {
			t.Fatalf("private reporter did not capture %v", tc.cause)
		}
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(logs.String()+rec.Body.String(), credential) {
			t.Error("readiness error should produce a generic 503")
		}
	}
}

func TestReadyDependency(t *testing.T) {
	mux := http.NewServeMux()
	NewInfoHandler().Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	check := func(path string) error {
		return probe.NewHTTPProbe("dispatch", http.MethodGet, server.URL+path, nil, probe.WithHTTPReadyStatus())(t.Context())
	}
	if err := check("/readyz"); err != nil {
		t.Fatalf("expected a working readiness probe, got %v", err)
	}
	if err := check("/healthz"); err == nil {
		t.Error("liveness success cannot satisfy a readiness requirement")
	}
}
