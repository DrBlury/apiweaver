package router

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/drblury/apiweaver/responder"
)

// New builds a router and panics on invalid startup configuration. Applications
// that report configuration errors at startup should call TryNew.
func New(apiHandle http.Handler, opts ...Option) *http.ServeMux {
	mux, err := TryNew(apiHandle, opts...)
	if err != nil {
		panic(err)
	}
	return mux
}

// TryNew returns router construction errors without starting any listeners.
func TryNew(apiHandle http.Handler, opts ...Option) (*http.ServeMux, error) {
	if apiHandle == nil {
		return nil, errors.New("router: handler cannot be nil")
	}

	settings := defaultOptions()
	for _, opt := range opts {
		if opt != nil {
			opt(settings)
		}
	}

	chain, err := settings.middlewareChain()
	if err != nil {
		return nil, err
	}
	finalHandler := applyMiddlewares(apiHandle, chain)
	if finalHandler == nil {
		return nil, errors.New("router: middleware returned a nil handler")
	}
	mux := http.NewServeMux()
	mux.Handle("/", finalHandler)
	return mux, nil
}

func applyMiddlewares(handler http.Handler, middlewares []Middleware) http.Handler {
	if len(middlewares) == 0 {
		return handler
	}

	for i := len(middlewares) - 1; i >= 0; i-- {
		middleware := middlewares[i]
		if middleware == nil {
			continue
		}
		handler = middleware(handler)
	}

	return handler
}

func loggingMiddleware(logger *slog.Logger, quietdownRoutes []string, hideHeaders []string) Middleware {
	logger.With(
		"QuietdownRoutes", quietdownRoutes,
		"HideHeaders", hideHeaders,
	).Debug("Config for logging middleware")

	quietRoutesCopy := cloneStrings(quietdownRoutes)
	redactedCopy := append(cloneStrings(hideHeaders), "Authorization", "Proxy-Authorization", "X-API-Key", "Cookie", "Set-Cookie")

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if logger.Enabled(r.Context(), slog.LevelDebug) && !shouldQuietRoute(r.URL.Path, quietRoutesCopy) {
				headers := cloneHeaders(r.Header)
				redactHeaders(headers, redactedCopy)

				attrs := []any{
					"Path", r.URL.Path,
					"Method", r.Method,
					"requestId", responder.RequestIDFromContext(r.Context()),
					"Header", headers,
				}

				if r.ContentLength > 0 {
					attrs = append(attrs, "ContentLength", r.ContentLength)
				}

				logger.DebugContext(r.Context(), "Request", attrs...)
			}

			next.ServeHTTP(w, r)
		})
	}
}

// CORS precedes authentication and OpenAPI validation, including errors.
func corsMiddleware(cfg CORSConfig) Middleware {
	headers := strings.Join(cfg.Headers, ",")
	methods := strings.Join(cfg.Methods, ",")
	exposed := strings.Join(cfg.ExposedHeaders, ",")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("Vary", "Origin")
			origin := r.Header.Get("Origin")
			allowed := origin != "" && len(r.Header.Values("Origin")) == 1 && allowedOrigin(origin, cfg.Origins)
			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				if exposed != "" {
					w.Header().Set("Access-Control-Expose-Headers", exposed)
				}
				if cfg.AllowCredentials {
					w.Header().Set("Access-Control-Allow-Credentials", "true")
				}
			}
			if r.Method != http.MethodOptions || origin == "" {
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Add("Vary", "Access-Control-Request-Method")
			w.Header().Add("Vary", "Access-Control-Request-Headers")
			if !allowed || !acceptsPreflight(cfg, r) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Methods", methods)
			w.Header().Set("Access-Control-Allow-Headers", headers)
			if r.Header.Get("Access-Control-Request-Method") != "" {
				w.WriteHeader(http.StatusNoContent)
			} else {
				w.WriteHeader(http.StatusOK)
			}
		})
	}
}

func acceptsPreflight(cfg CORSConfig, r *http.Request) bool {
	method := r.Header.Get("Access-Control-Request-Method")
	if method != "" && !slices.Contains(cfg.Methods, method) && !slices.Contains(cfg.Methods, "*") {
		return false
	}
	for _, line := range r.Header.Values("Access-Control-Request-Headers") {
		for name := range strings.SplitSeq(line, ",") {
			if !slices.ContainsFunc(cfg.Headers, func(s string) bool { return s == "*" || strings.EqualFold(s, strings.TrimSpace(name)) }) {
				return false
			}
		}
	}
	return true
}

func timeoutMiddleware(timeout time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.TimeoutHandler(next, timeout, "Timeout")
	}
}

func allowedOrigin(origin string, allowed []string) bool {
	for _, candidate := range allowed {
		if candidate == "*" || candidate == origin {
			return true
		}
	}

	return false
}

func shouldQuietRoute(path string, quietdownRoutes []string) bool {
	for _, quietPath := range quietdownRoutes {
		if path == quietPath {
			return true
		}
	}

	return false
}

func cloneHeaders(src http.Header) http.Header { return src.Clone() }

func redactHeaders(headers http.Header, hide []string) {
	for k := range headers {
		if slices.ContainsFunc(hide, func(h string) bool { return strings.EqualFold(k, h) }) {
			headers[k] = []string{"[REDACTED]"}
		}
	}
}
