package responder_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drblury/apiweaver/responder"
)

func readProblem(t *testing.T, w *httptest.ResponseRecorder, status int) responder.ProblemDetails {
	t.Helper()
	var p responder.ProblemDetails
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("unreadable problem: %v (%s)", err, w.Body)
	}
	if p.Status != status || w.Code != status || w.Header().Get("Content-Type") != "application/problem+json" || p.TraceID == "" || w.Header().Get(responder.RequestIDHeader) != p.TraceID || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected problem %d, received %d %v %+v", status, w.Code, w.Header(), p)
	}
	return p
}

func TestReadRequestBody(t *testing.T) {
	const valid = `{"name":"a"}`
	strict := responder.NewResponder(responder.WithStrictJSON(), responder.WithMaxBodyBytes(24))
	for _, tc := range []struct {
		name, content, body string
		streamed            bool
		status              int
	}{
		{"json", "application/json; charset=utf-8", valid + " \n", false, 200},
		{"suffix", "application/vnd.demo+json", valid, true, 200},
		{"exact", "application/json", valid + strings.Repeat(" ", 12), true, 200},
		{"too large", "application/json", valid + strings.Repeat(" ", 13), false, 413},
		{"chunked", "application/json", valid + strings.Repeat(" ", 13), true, 413},
		{"too large before value", "application/json", strings.Repeat(" ", 40) + valid, true, 413},
		{"trailing", "application/json", valid + "abcdef", true, 400},
		{"two", "application/json", valid + valid, false, 400},
		{"unknown field", "application/json", `{"private":true}`, false, 400},
		{"wrong type", "application/json", `{"name":0}`, false, 400},
		{"missing content type", "", valid, true, 415},
		{"wrong content type", "text/json", valid, false, 415},
		{"blank", "application/json", "  ", false, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.content)
			if tc.streamed {
				r.ContentLength = -1
			}
			w := httptest.NewRecorder()
			var dst struct {
				Name string `json:"name"`
			}
			ok := strict.ReadRequestBody(w, r, &dst)
			if ok != (tc.status == 200) || ok && dst.Name != "a" {
				t.Fatalf("ok=%v, dst=%+v, response=%s", ok, dst, w.Body)
			}
			if !ok {
				readProblem(t, w, tc.status)
			}
		})
	}
}

func TestDecodeConfiguration(t *testing.T) {
	r := responder.NewResponder()
	w := httptest.NewRecorder()
	if r.ReadRequestBody(w, nil, nil) {
		t.Fatal("empty request accepted")
	}
	readProblem(t, w, 400)
	w = httptest.NewRecorder()
	if r.ReadRequestBody(w, httptest.NewRequest("POST", "/", strings.NewReader("{}")), struct{}{}) {
		t.Fatal("non-pointer accepted")
	}
	readProblem(t, w, 500)
	var s struct{}
	w = httptest.NewRecorder()
	if !r.ReadRequestBody(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"ignore":true}`)), &s) {
		t.Fatal("permissive mode broke")
	}
}

func TestPrivateCauseAndPublicDetails(t *testing.T) {
	cause := errors.New("private service connection")
	var logs bytes.Buffer
	var reportIDs []string
	r := responder.NewResponder(
		responder.WithLogger(slog.New(slog.NewTextHandler(&logs, nil))),
		responder.WithErrorReporter(func(ctx context.Context, status int, err error) {
			if !errors.Is(err, cause) {
				t.Error("original error not reported")
			}
			reportIDs = append(reportIDs, responder.RequestIDFromContext(ctx))
		}),
		responder.WithStatusMetadata(409, responder.StatusMetadata{Title: "Already claimed", LogLevel: slog.LevelInfo, LogMsg: "conflict"}),
	)
	req := httptest.NewRequest("GET", "/work%20item?key=private", nil)
	req = req.WithContext(responder.WithRequestID(req.Context(), "service.v2-7:98"))
	for _, tc := range []struct {
		err    error
		status int
		detail string
	}{
		{fmt.Errorf("private context: %w", cause), 500, "Internal Server Error"},
		{fmt.Errorf("private context: %w", responder.PublicError(409, "Choose another name.", cause)), 409, "Choose another name."},
		{responder.PublicError(503, "Try later.", cause), 503, "Try later."},
		{responder.PublicError(202, "private misuse", cause), 500, "Internal Server Error"},
	} {
		w := httptest.NewRecorder()
		r.HandleErrors(w, req, tc.err)
		p := readProblem(t, w, tc.status)
		if p.Instance != "/work%20item" || p.TraceID != "service.v2-7:98" || p.Detail != tc.detail || p.Status == 409 && p.Title != "Already claimed" {
			t.Fatalf("unexpected problem: %+v", p)
		}
		if strings.Contains(w.Body.String()+logs.String(), "private") {
			t.Fatal("private details escaped")
		}
	}
	if !strings.Contains(logs.String(), "level=INFO msg=conflict") || len(reportIDs) != 4 {
		t.Fatalf("logs %q, reports %v", &logs, reportIDs)
	}
	for _, id := range reportIDs {
		if id != "service.v2-7:98" {
			t.Error("report ID changed")
		}
	}
}

func TestRequestIDsAndEmptyResponses(t *testing.T) {
	for _, id := range []string{"", "a\r\nb", " a", "a b", strings.Repeat("a", 129)} {
		first := responder.RequestIDFromContext(responder.WithRequestID(t.Context(), id))
		second := responder.RequestIDFromContext(responder.WithRequestID(t.Context(), id))
		if len(first) != 26 || first == id || first == second {
			t.Fatal("expected a fresh ID")
		}
	}
	r := responder.NewResponder()
	for _, tc := range []struct {
		method string
		status int
	}{
		{"HEAD", 200}, {"HEAD", 404}, {"GET", 204}, {"GET", 205}, {"GET", 304},
	} {
		req := httptest.NewRequest(tc.method, "/", nil)
		w := httptest.NewRecorder()
		r.RespondWithJSON(w, req, tc.status, make(chan int))
		if w.Code != tc.status || w.Body.Len() != 0 {
			t.Errorf("%v: %d %s", tc, w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	r.RespondWithJSON(w, nil, 200, make(chan int))
	readProblem(t, w, 500)
}
