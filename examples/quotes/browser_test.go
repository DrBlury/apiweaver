//go:build browser

package main

import (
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
func receiptExplorer() http.Handler {
	const openapi = `{
		"openapi":"3.0.3", "info":{"title":"Orders","version":"1"},
		"paths":{
			"/orders":{"post":{"operationId":"submit","x-hatch-publish":"orders.created","x-hatch-receipt":true,
				"responses":{"202":{"description":"Accepted"}}}},
			"/orders/{id}":{"get":{"operationId":"receipt",
				"parameters":[{"in":"path","name":"id","required":true,"schema":{"type":"string"}}],
				"responses":{"200":{"description":"Completed"},"404":{"description":"Pending"}}}}
		}
	}`
	const asyncapi = `{
		"asyncapi":"3.0.0", "info":{"title":"Order events","version":"1"},
		"channels":{"orders.created":{"address":"orders.created","messages":{"order":{"x-hatch-operation-id":"submit"}}}}
	}`
	mux := http.NewServeMux()
	info.NewInfoHandler(
		info.WithBaseURL("/shop"), info.WithHatchExplorer("Shop"), info.WithOfflineAsyncAPI(),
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
	mux := http.NewServeMux()
	mux.Handle("/shop/", http.StripPrefix("/shop", receiptExplorer()))
	mux.Handle("/", handler)
	server := httptest.NewServer(mux)
	defer server.Close()
	cmd := exec.CommandContext(t.Context(), "node", "--test", "--test-timeout=210000", "browser.test.js")
	cmd.Dir = filepath.Join("..", "..", "tests", "browser")
	cmd.Env = append(os.Environ(), "QUOTES_URL="+server.URL)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
