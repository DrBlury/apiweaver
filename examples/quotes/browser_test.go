//go:build browser

package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/drblury/apiweaver/info"
)

// Serve the real linked viewers under a prefix. Playwright controls delivery
// timing and receipt IDs without needing a running queue or database.
func receiptExplorer(apiPort, dashboardPort int) http.Handler {
	const openapi = `{
		"openapi":"3.0.3", "info":{"title":"Orders","version":"1"},
		"components":{"securitySchemes":{"app":{"type":"http","scheme":"bearer"}}},
		"paths":{
			"/orders":{"post":{"operationId":"submit","x-hatch-publish":"orders.created","x-hatch-receipt":true,
				"responses":{"202":{"description":"Accepted"}}}},
			"/orders/{id}":{"get":{"operationId":"receipt",
				"parameters":[{"in":"path","name":"id","required":true,"schema":{"type":"string"}}],
				"responses":{"200":{"description":"Completed"},"404":{"description":"Pending"}}}},
			"/warehouses/{scope}/commands":{"post":{"operationId":"queue","security":[{"app":[]}],
				"x-hatch-publish":"inventory.commands","x-hatch-receipt":true,"x-hatch-receipt-path":"/operations/{id}",
				"parameters":[
					{"name":"scope","in":"path","required":true,"schema":{"type":"string","example":"sample"}},
					{"name":"Idempotency-Key","in":"header","required":true,"schema":{"type":"string","pattern":"^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$"}}
				],
				"requestBody":{"required":true,"content":{"application/json":{"schema":{"type":"object","example":{"action":"reserve"}}}}},
				"responses":{"202":{"description":"Accepted"},"200":{"description":"Replay"}}}},
			"/operations/{id}":{"get":{"operationId":"operation","security":[{"app":[]}],
				"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"string"}}],
				"responses":{"200":{"description":"Completed"},"202":{"description":"Pending"}}}}
		}
	}`
	const asyncapi = `{
		"asyncapi":"3.0.0", "info":{"title":"Order events","version":"1"},
		"channels":{
			"orders.created":{"address":"orders.created","messages":{"order":{"x-hatch-operation-id":"submit"}}},
			"inventory.commands":{"address":"inventory.commands","messages":{"command":{"x-hatch-operation-id":"queue"}}}
		}
	}`
	mux := http.NewServeMux()
	info.NewInfoHandler(
		info.WithBaseURL("/shop"), info.WithHatchExplorer("Shop"), info.WithHatchLiveFlow(apiPort, dashboardPort), info.WithOfflineAsyncAPI(),
		info.WithSwaggerProvider(func() ([]byte, error) { return []byte(openapi), nil }),
		info.WithAsyncAPIProvider(func() ([]byte, error) { return []byte(asyncapi), nil }),
	).Register(mux)
	return mux
}

// TestBrowser starts the real API on an ephemeral loopback port and owns its
// lifetime even when a browser process exits unsuccessfully.
func TestBrowser(t *testing.T) {
	handler, err := service(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// Use a second local listener to verify that the request ID stays in
	// the fragment and no credential or referring URL crosses to it.
	flow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.RequestURI() != "/" || r.Referer() != "" || r.Header.Get("Authorization") != "" {
			http.Error(w, "Unexpected handoff", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Local flow"))
	}))
	defer flow.Close()
	port := func(s *httptest.Server) int {
		tcp, ok := s.Listener.Addr().(*net.TCPAddr)
		if !ok {
			t.Fatal("expected a local TCP listener")
		}
		return tcp.Port
	}
	mux := http.NewServeMux()
	server := httptest.NewUnstartedServer(mux)
	mux.Handle("/shop/", http.StripPrefix("/shop", receiptExplorer(port(server), port(flow))))
	mux.Handle("/", handler)
	server.Start()
	defer server.Close()
	cmd := exec.CommandContext(t.Context(), "node", "--test", "--test-timeout=210000", "browser.test.js")
	cmd.Dir = filepath.Join("..", "..", "tests", "browser")
	cmd.Env = append(os.Environ(), "QUOTES_URL="+server.URL, "FLOW_URL="+flow.URL)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
