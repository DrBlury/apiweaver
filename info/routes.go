package info

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"time"
	"unicode/utf8"
)

// Register mounts the standard GET and HEAD endpoints on mux. Both JSON and
// HTML documentation routes are added only for specs with a configured provider.
// Register once on a given mux. Use individual methods for custom paths or auth.
func (ih *InfoHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", ih.GetHealthz)
	mux.HandleFunc("GET /readyz", ih.GetReadyz)
	mux.HandleFunc("GET /info/status", ih.GetStatus)
	mux.HandleFunc("GET /info/version", ih.GetVersion)
	if ih.swaggerProvider != nil {
		mux.HandleFunc("GET /info/openapi.json", ih.GetOpenAPIJSON)
		mux.HandleFunc("GET /info/openapi.html", ih.GetOpenAPIHTML)
	}
	if ih.asyncapiProvider != nil {
		mux.HandleFunc("GET /info/asyncapi.json", ih.GetAsyncAPIJSON)
		mux.HandleFunc("GET /info/asyncapi.html", ih.GetAsyncAPIHTML)
	}
}

// GetStatus returns a simple health payload that can be used for lightweight diagnostics.
func (ih *InfoHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	ih.respondProbe(w, r, http.StatusOK, "HEALTHY")
}

// GetHealthz implements the liveness probe recommended for Kubernetes.
func (ih *InfoHandler) GetHealthz(w http.ResponseWriter, r *http.Request) {
	if err := ih.runChecks(r.Context(), ih.livenessChecks); err != nil {
		ih.HandleAPIError(w, r, http.StatusServiceUnavailable, err, "liveness probe failed")
		return
	}
	ih.respondProbe(w, r, http.StatusOK, "ok")
}

// GetReadyz implements the readiness probe recommended for Kubernetes.
func (ih *InfoHandler) GetReadyz(w http.ResponseWriter, r *http.Request) {
	if err := ih.runChecks(r.Context(), ih.readinessChecks); err != nil {
		ih.HandleAPIError(w, r, http.StatusServiceUnavailable, err, "readiness probe failed")
		return
	}
	ih.respondProbe(w, r, http.StatusOK, "ready")
}

// GetVersion returns the structure provided by the configured InfoProvider.
func (ih *InfoHandler) GetVersion(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	payload := ih.infoProvider()
	if payload == nil {
		payload = map[string]string{}
	}
	ih.RespondWithJSON(w, r, http.StatusOK, payload)
}

// GetOpenAPIJSON serves the configured OpenAPI JSON document.
func (ih *InfoHandler) GetOpenAPIJSON(w http.ResponseWriter, r *http.Request) {
	ih.serveDocument(w, r, "OpenAPI", ih.swaggerProvider)
}

// GetOpenAPIHTML renders the selected OpenAPI viewer.
func (ih *InfoHandler) GetOpenAPIHTML(w http.ResponseWriter, r *http.Request) {
	ih.serveViewer(w, r, ih.openapiTemplate, ih.dataProvider)
}

// GetAsyncAPIJSON serves the configured AsyncAPI JSON document.
func (ih *InfoHandler) GetAsyncAPIJSON(w http.ResponseWriter, r *http.Request) {
	ih.serveDocument(w, r, "AsyncAPI", ih.asyncapiProvider)
}

// GetAsyncAPIHTML renders the selected AsyncAPI viewer.
func (ih *InfoHandler) GetAsyncAPIHTML(w http.ResponseWriter, r *http.Request) {
	ih.serveViewer(w, r, ih.asyncapiTemplate, ih.asyncapiDataProvider)
}

func (ih *InfoHandler) serveDocument(w http.ResponseWriter, r *http.Request, kind string, load func() ([]byte, error)) {
	if load == nil {
		ih.HandleInternalServerError(w, r, fmt.Errorf("%s provider not configured", kind))
		return
	}
	raw, err := load()
	if err != nil {
		ih.HandleInternalServerError(w, r, err, "failed to load "+kind+" spec")
		return
	}
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || !utf8.Valid(raw) || !json.Valid(raw) {
		ih.HandleInternalServerError(w, r, fmt.Errorf("%s provider must return a JSON object", kind))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(raw)))
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(raw))
}

func (ih *InfoHandler) serveViewer(w http.ResponseWriter, r *http.Request, view *template.Template, dataFor func(*http.Request, string) any) {
	if view == nil {
		ih.HandleInternalServerError(w, r, errors.New("documentation template not configured"))
		return
	}
	var data any
	if dataFor != nil {
		data = dataFor(r, ih.baseURL)
	}
	if data == nil {
		data = defaultTemplateDataProvider(r, ih.baseURL)
	}

	// Execution can fail after partial output. Commit only a complete page.
	var page bytes.Buffer
	if err := view.Execute(&page, data); err != nil {
		ih.HandleInternalServerError(w, r, err, "failed to render documentation")
		return
	}
	w.Header().Set("Content-Type", "text/html")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(page.Bytes()))
}
