package info

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfflineOpenAPI(t *testing.T) {
	for _, tc := range []struct {
		name     string
		option   InfoOption
		brand    string
		variable string
	}{
		{"standalone", WithOfflineOpenAPI(), "APIWeaver", "$API_TOKEN"},
		{"Hatch", WithHatchExplorer("dispatch"), "dispatch", "$HATCH_API_TOKEN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewInfoHandler(tc.option, WithBaseURL("/dispatch/"))
			rec := serve(http.HandlerFunc(h.GetOpenAPIHTML), http.MethodGet, "/info/openapi.html")
			if rec.Code != http.StatusOK {
				t.Fatalf("unexpected page response %d %s", rec.Code, rec.Body)
			}
			body := rec.Body.String()
			for _, want := range []string{
				tc.brand, tc.variable, `data-base="/dispatch"`, `id="token"`, `type="password"`, `id="copy"`, `id="follow"`,
				`id="appearance"`, `value="system"`, `value="light"`, `value="dark"`,
				"X-Request-ID", "MIT License", "Copyright (c) 2025 Protoflow CLI Contributors", "same-origin", `redirect: "error"`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q", want)
				}
			}
			for _, unwanted := range []string{"https://", "http://", "localStorage", "sessionStorage", "innerHTML", `<script src=`, `id="events-link"`} {
				if strings.Contains(body, unwanted) {
					t.Errorf("unexpected %q", unwanted)
				}
			}
		})
	}
}

func TestHatchTraceOptIn(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []InfoOption
		want    bool
	}{
		{"default", []InfoOption{WithHatchExplorer("parcel")}, false},
		{"generic", []InfoOption{WithHatchTrace(), WithOfflineOpenAPI()}, false},
		{"before", []InfoOption{WithHatchTrace(), WithHatchExplorer("parcel")}, true},
		{"after", []InfoOption{WithHatchExplorer("parcel"), WithHatchTrace()}, true},
		{"overridden", []InfoOption{WithHatchExplorer("parcel"), WithHatchTrace(), WithOfflineOpenAPI()}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewInfoHandler(tc.options...)
			rec := serve(http.HandlerFunc(h.GetOpenAPIHTML), http.MethodGet, "/info/openapi.html")
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `id="copy-trace"`) != tc.want {
				t.Fatalf("unexpected trace option, status %d, want trace control %v", rec.Code, tc.want)
			}
		})
	}
}

func TestLiveFlowLinkRequiresConfiguredLocalPorts(t *testing.T) {
	for _, tc := range []struct {
		api, dashboard int
		origin         string
		want           bool
	}{
		{8080, 8081, "http://127.0.0.1:8080", true},
		{8127, 9145, "http://localhost:8127", true},
		{80, 8081, "http://[::1]", true},
		{8100, 8081, "http://[::1]:8100", true},
		{8080, 8081, "https://localhost:8080", false},
		{8080, 8081, "http://localhost:8082", false},
		{8080, 8081, "http://localhost.example:8080", false},
		{8080, 8081, "http://example.test:8080", false},
		{8080, 8080, "http://localhost:8080", false},
		{8080, 65536, "http://localhost:8080", false},
		{8080, 0, "http://localhost:8080", false},
		{0, 8081, "http://localhost:8080", false},
	} {
		h := NewInfoHandler(WithHatchLiveFlow(tc.api, tc.dashboard), WithHatchExplorer("parcel"))
		rec := httptest.NewRecorder()
		h.GetOpenAPIHTML(rec, httptest.NewRequest(http.MethodGet, tc.origin+"/info/openapi.html", nil))
		html := rec.Body.String()
		if rec.Code != http.StatusOK || strings.Contains(html, `id="open-flow"`) != tc.want || !strings.Contains(html, `id="copy-trace"`) {
			t.Fatalf("unexpected viewer for %s (%d → %d), want link %v", tc.origin, tc.api, tc.dashboard, tc.want)
		}
	}
}

func TestOfflineExplorerLinksAndMarkup(t *testing.T) {
	mux := http.NewServeMux()
	NewInfoHandler(
		WithHatchExplorer(`</title><script>window.injected=true</script>`),
		WithOfflineAsyncAPI(),
		WithSwaggerProvider(func() ([]byte, error) { return []byte(`{"openapi":"3.1.0"}`), nil }),
		WithAsyncAPIProvider(func() ([]byte, error) { return []byte(`{"asyncapi":"3.0.0"}`), nil }),
	).Register(mux)
	for path, id := range map[string]string{
		"/info/openapi.html":  "events-link",
		"/info/asyncapi.html": "http-link",
	} {
		rec := serve(mux, http.MethodGet, path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="`+id+`"`) {
			t.Errorf("missing cross-link %s in %s", id, path)
		}
		extensions := []string{"x-hatch-forward", "x-hatch-forwards", "x-hatch-operation-ids", "hatch try "}
		if path == "/info/openapi.html" {
			extensions = []string{"x-hatch-publish", "x-hatch-receipt", "x-hatch-receipt-path", "correlation_id", "Hatch-Submission-ID", "Idempotency-Replayed"}
		}
		for _, extension := range extensions {
			if !strings.Contains(rec.Body.String(), extension) {
				t.Errorf("missing support for %s in %s", extension, path)
			}
		}
		if strings.Contains(rec.Body.String(), "<script>window.injected") {
			t.Errorf("unescaped project name in %s", path)
		}
	}
}
