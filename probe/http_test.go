package probe

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type testBody struct {
	*strings.Reader
	closed bool
}

func (b *testBody) Close() error {
	b.closed = true
	return nil
}

func TestHTTPReadyStatus(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		ok   bool
	}{
		{"healthy", `{"status":"ready","availability":true}`, true},
		{"not ready", `{"status":"starting"}`, false},
		{"wrong path", `{"status":"ok"}`, false},
		{"malformed", `{"status":`, false},
		{"extra data", `{"status":"ready"} {}`, false},
		{"not JSON", "<html>login</html>", false},
		{"oversized", `{"status":"ready"}` + strings.Repeat(" ", 4096), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &testBody{Reader: strings.NewReader(tc.text)}
			client := &stubHTTPClient{resp: &http.Response{StatusCode: http.StatusOK, Body: body}}
			check := NewHTTPProbe("dispatch", http.MethodGet, "https://example.invalid", client, WithHTTPReadyStatus())
			if err := check(t.Context()); (err == nil) != tc.ok {
				t.Errorf("expected success %v, got %v", tc.ok, err)
			}
			if !body.closed {
				t.Error("response body left open")
			}
		})
	}
}

func TestHTTPResponseDrainIsBounded(t *testing.T) {
	for _, drain := range []bool{false, true} {
		body := &testBody{Reader: strings.NewReader(strings.Repeat(" ", 128<<10))}
		client := &stubHTTPClient{resp: &http.Response{StatusCode: http.StatusOK, Body: body}}
		check := NewHTTPProbe("storage", "GET", "https://example.invalid", nil, WithHTTPClient(client), WithHTTPDrainResponseBody(drain))
		if err := check(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !body.closed || (drain && body.Len() != 64<<10) || (!drain && body.Len() != 128<<10) {
			t.Errorf("drain %v left %d bytes, closed %v", drain, body.Len(), body.closed)
		}
	}
}

func TestDefaultHTTPProbeRejectsRedirects(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Redirect(w, r, "/login", http.StatusFound)
	}))
	defer target.Close()
	check := NewHTTPProbe("dispatch", http.MethodGet, target.URL, nil)
	if err := check(t.Context()); err == nil || !strings.Contains(err.Error(), "302") {
		t.Errorf("expected rejection of redirect to login, got %v", err)
	}
	if err := NewHTTPProbe("dispatch", http.MethodGet, target.URL, target.Client())(t.Context()); err != nil {
		t.Errorf("explicit client should preserve redirect policy: %v", err)
	}
	if client, ok := buildHTTPProbeConfig(nil).client.(*http.Client); !ok || client.Timeout != 2*time.Second {
		t.Error("default client must enforce a two-second timeout")
	}
}

func TestHTTPFailsOnIncompleteResponse(t *testing.T) {
	for _, resp := range []*http.Response{nil, {StatusCode: http.StatusOK}} {
		client := &stubHTTPClient{resp: resp}
		if err := NewHTTPProbe("dispatch", "", "https://example.invalid", client)(context.Background()); err == nil {
			t.Error("nil response or body must fail")
		}
	}
	client := &stubHTTPClient{resp: &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(""))}}
	if err := NewHTTPProbe("dispatch", http.MethodHead, "https://example.invalid", client)(t.Context()); err != nil {
		t.Errorf("empty body should pass for HEAD: %v", err)
	}
}
