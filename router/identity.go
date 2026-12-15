package router

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/drblury/apiweaver/responder"
	"github.com/getkin/kin-openapi/openapi3filter"
)

// WithTrustedRequestIDs accepts one bounded X-Request-ID from a trusted
// upstream proxy. By default the router creates a fresh ID on every request.
func WithTrustedRequestIDs() Option { return func(o *options) { o.trustIDs = true } }

func requestIDs(trust bool) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := responder.RequestIDFromContext(r.Context())
			if id == "" && trust && len(r.Header.Values(responder.RequestIDHeader)) == 1 {
				id = r.Header.Get(responder.RequestIDHeader)
			}
			ctx := responder.WithRequestID(r.Context(), id)
			w.Header().Set(responder.RequestIDHeader, responder.RequestIDFromContext(ctx))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// WithBearerToken protects every method and path, except GET and HEAD on the
// exact public paths supplied here. It removes the credential before calling
// application code. Use for single-token services, not per-user sessions.
func WithBearerToken(token string, publicPaths ...string) Option {
	paths := slices.Clone(publicPaths)
	hash := sha256.Sum256([]byte(token))
	valid := token != "" && !strings.ContainsAny(token, " \t\r\n")
	return func(o *options) {
		o.bearer = &tokenPolicy{hash: hash, valid: valid, public: paths}
	}
}

// WithAuthenticationFunc configures OpenAPI security scheme checks. Protected
// operations fail closed when no authenticator handles the declared scheme.
func WithAuthenticationFunc(fn openapi3filter.AuthenticationFunc) Option {
	return func(o *options) { o.authenticate = fn }
}

type tokenPolicy struct {
	hash   [sha256.Size]byte
	valid  bool
	public []string
}
type tokenAuthenticated struct{}

func (p *tokenPolicy) validRequest(r *http.Request) bool {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return false
	}
	scheme, value, _ := strings.Cut(values[0], " ")
	supplied := sha256.Sum256([]byte(value))
	return strings.EqualFold(scheme, "Bearer") && subtle.ConstantTimeCompare(supplied[:], p.hash[:]) == 1
}

func (p *tokenPolicy) middleware(resp *responder.Responder) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			public := (r.Method == http.MethodGet || r.Method == http.MethodHead) && slices.Contains(p.public, r.URL.EscapedPath())
			if !public {
				if !p.validRequest(r) {
					w.Header().Set("WWW-Authenticate", "Bearer")
					resp.HandleErrors(w, r, responder.PublicError(http.StatusUnauthorized, "A valid bearer token is required.", nil))
					return
				}
				ctx = context.WithValue(ctx, tokenAuthenticated{}, true)
			}
			clean := r.Clone(ctx)
			clean.Header.Del("Authorization")
			next.ServeHTTP(w, clean)
		})
	}
}

func (o *options) checkAuthentication(ctx context.Context, in *openapi3filter.AuthenticationInput) error {
	if o.bearer != nil && in.SecurityScheme != nil && in.SecurityScheme.Type == "http" && strings.EqualFold(in.SecurityScheme.Scheme, "bearer") && ctx.Value(tokenAuthenticated{}) == true {
		return nil
	}
	if o.authenticate != nil {
		return o.authenticate(ctx, in)
	}
	return errors.New("no authenticator for OpenAPI security requirement")
}
