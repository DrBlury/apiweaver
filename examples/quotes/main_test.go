package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/drblury/apiweaver/responder"
)

func TestQuoteServerKeepsAnOccupiedPortInUse(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	server, err := listen(busy.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if server.Addr().String() == busy.Addr().String() || !strings.HasPrefix(server.Addr().String(), "127.0.0.1:") {
		t.Fatalf("unexpected address %s", server.Addr())
	}
}

func TestQuoteService(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h, err := service(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, ln, h) }()
	base := "http://" + ln.Addr().String()
	client := &http.Client{Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	for _, tc := range []struct {
		path, input string
		status      int
		contains    string
	}{
		{"/readyz", "", 200, "ready"},
		{"/info/openapi.html", "", 200, "API explorer"},
		{"/info/openapi.json", "", 200, "previewQuote"},
		{"/quotes", `{"quantity":2,"unit_cents":1590}`, 200, `"total_cents":3180`},
		{"/quotes", `{"quantity":0,"unit_cents":10}`, 400, "traceId"},
		{"/quotes", `{"quantity":2,"unit_cents":3,"private":"test"}`, 400, "traceId"},
		{"/quotes", strings.Repeat("x", 4097), 413, "traceId"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			method := "GET"
			if tc.input != "" {
				method = "POST"
			}
			check(t, client, method, base+tc.path, tc.input, tc.status, tc.contains)
		})
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(7 * time.Second):
		t.Fatal("failed to drain")
	}
}

func check(t *testing.T, client *http.Client, method, url, input string, status int, contains string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	r, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	data, err := io.ReadAll(r.Body)
	if err != nil || r.StatusCode != status || !strings.Contains(string(data), contains) {
		t.Fatalf("expected %d and %q, got %d: %.200s %v", status, contains, r.StatusCode, data, err)
	}
	if status >= 400 {
		var p responder.ProblemDetails
		if err := json.Unmarshal(data, &p); err != nil || p.TraceID == "" || p.TraceID != r.Header.Get(responder.RequestIDHeader) {
			t.Fatalf("missing request ID: %s", data)
		}
	}
}
