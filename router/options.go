package router

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/drblury/apiweaver/responder"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
)

// Middleware wraps an http.Handler to produce a new http.Handler.
type Middleware func(http.Handler) http.Handler

// Option configures the router via the functional options pattern.
type Option func(*options)

type options struct {
	config        Config
	logger        *slog.Logger
	swagger       *openapi3.T
	prepend       []Middleware
	append        []Middleware
	override      []Middleware
	enableOpenAPI bool
	enableCORS    bool
	enableTimeout bool
	enableLogging bool
	trustIDs      bool
	authenticate  openapi3filter.AuthenticationFunc
	bearer        *tokenPolicy
	problems      *responder.Responder
	bodyLimit     int64
}

func defaultOptions() *options {
	return &options{
		config: Config{
			Timeout: 30 * time.Second,
		},
		logger:        slog.Default(),
		enableOpenAPI: true,
		enableCORS:    true,
		enableTimeout: true,
		enableLogging: true,
	}
}

// WithResponder customizes the problem responses emitted by the router.
func WithResponder(r *responder.Responder) Option {
	return func(o *options) { o.problems = r }
}

// WithBodyLimit sets the maximum body size in bytes before any OpenAPI
// validation, including authentication. Zero uses the default on OpenAPI
// routes and leaves unvalidated handlers in control of their own limit.
func WithBodyLimit(limit int64) Option {
	return func(o *options) { o.bodyLimit = limit }
}

func (o *options) validate() error {
	if o.bodyLimit < 0 {
		return errors.New("router: body limit must not be negative")
	}
	if o.authenticate != nil && (len(o.override) > 0 || !o.enableOpenAPI || o.swagger == nil) {
		return errors.New("router: an OpenAPI authenticator requires active OpenAPI validation")
	}
	if o.bearer != nil {
		if len(o.override) > 0 {
			return errors.New("router: middleware override would disable bearer authentication")
		}
		if !o.bearer.valid {
			return errors.New("router: supply a nonempty bearer token without whitespace")
		}
		for _, p := range o.bearer.public {
			if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "?#{}") {
				return errors.New("router: supply exact public GET paths")
			}
		}
	}
	if o.enableCORS && o.config.CORS.AllowCredentials && slices.Contains(o.config.CORS.Origins, "*") {
		return errors.New("router: credentialed CORS requires explicit origins")
	}
	return nil
}

func (o *options) middlewareChain() ([]Middleware, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	if len(o.override) > 0 {
		return slices.Clone(o.override), nil
	}
	if o.problems == nil {
		o.problems = responder.NewResponder(responder.WithLogger(o.logger))
	}
	chain := slices.Clone(o.prepend)
	chain = append(chain, requestIDs(o.trustIDs))
	if o.enableCORS && shouldApplyCORS(o.config.CORS) {
		chain = append(chain, corsMiddleware(o.config.CORS))
	}
	if o.bearer != nil {
		chain = append(chain, o.bearer.middleware(o.problems))
	}
	chain, err := o.withValidation(chain)
	if err != nil {
		return nil, err
	}
	if o.enableTimeout && o.config.Timeout > 0 {
		chain = append(chain, timeoutMiddleware(o.config.Timeout))
	}
	if o.enableLogging && o.logger != nil {
		chain = append(chain, loggingMiddleware(o.logger, o.config.QuietdownRoutes, o.config.HideHeaders))
	}
	return append(chain, o.append...), nil
}

func (o *options) withValidation(chain []Middleware) ([]Middleware, error) {
	if o.bodyLimit == 0 && o.enableOpenAPI && o.swagger != nil {
		o.bodyLimit = responder.DefaultMaxBodyBytes
	}
	if o.bodyLimit > 0 {
		chain = append(chain, limitBody(o.bodyLimit, o.problems))
	}
	if o.enableOpenAPI && o.swagger != nil {
		validator, err := o.validator()
		if err != nil {
			return nil, err
		}
		chain = append(chain, validator)
	}
	return chain, nil
}

// WithConfig replaces the router configuration with the provided value.
func WithConfig(cfg Config) Option {
	configCopy := sanitizeConfig(cfg)
	return func(o *options) {
		o.config = configCopy
	}
}

// WithConfigMutator applies a mutation to the router configuration after defaults are set.
func WithConfigMutator(mutator func(*Config)) Option {
	return func(o *options) {
		if mutator != nil {
			mutator(&o.config)
		}
	}
}

// WithLogger provides the structured logger to be used by the logging middleware.
func WithLogger(logger *slog.Logger) Option {
	return func(o *options) {
		o.logger = logger
	}
}

// WithSwagger wires the OpenAPI document for request validation.
func WithSwagger(swagger *openapi3.T) Option {
	return func(o *options) {
		o.swagger = swagger
	}
}

// WithMiddlewares prepends custom middlewares ahead of the default chain.
func WithMiddlewares(middlewares ...Middleware) Option {
	return func(o *options) {
		o.prepend = append(o.prepend, middlewares...)
	}
}

// WithTrailingMiddlewares appends middlewares after the default chain.
func WithTrailingMiddlewares(middlewares ...Middleware) Option {
	return func(o *options) {
		o.append = append(o.append, middlewares...)
	}
}

// WithMiddlewareChain fully overrides the middleware chain with the provided sequence.
func WithMiddlewareChain(middlewares ...Middleware) Option {
	cloned := make([]Middleware, len(middlewares))
	copy(cloned, middlewares)
	return func(o *options) {
		o.override = cloned
	}
}

// WithoutOpenAPIValidation disables the OpenAPI validation middleware.
func WithoutOpenAPIValidation() Option {
	return func(o *options) {
		o.enableOpenAPI = false
	}
}

// WithoutCORSMiddleware disables the CORS middleware regardless of configuration.
func WithoutCORSMiddleware() Option {
	return func(o *options) {
		o.enableCORS = false
	}
}

// WithoutTimeoutMiddleware disables the timeout middleware.
func WithoutTimeoutMiddleware() Option {
	return func(o *options) {
		o.enableTimeout = false
	}
}

// WithoutLoggingMiddleware disables the logging middleware.
func WithoutLoggingMiddleware() Option {
	return func(o *options) {
		o.enableLogging = false
	}
}

func sanitizeConfig(cfg Config) Config {
	cfg.QuietdownRoutes = cloneStrings(cfg.QuietdownRoutes)
	cfg.HideHeaders = cloneStrings(cfg.HideHeaders)
	cfg.CORS = sanitizeCORSConfig(cfg.CORS)
	return cfg
}

func sanitizeCORSConfig(cfg CORSConfig) CORSConfig {
	cfg.Headers = cloneStrings(cfg.Headers)
	cfg.Methods = cloneStrings(cfg.Methods)
	cfg.Origins = cloneStrings(cfg.Origins)
	cfg.ExposedHeaders = cloneStrings(cfg.ExposedHeaders)
	return cfg
}

func cloneStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	cloned := make([]string, len(values))
	copy(cloned, values)
	return cloned
}

func shouldApplyCORS(cfg CORSConfig) bool {
	return len(cfg.Origins) > 0
}
