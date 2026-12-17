# Route a validated API

`TryNew` returns a configured `*http.ServeMux` or a configuration error. `New` remains available for applications that prefer a panic on startup failure. See the [complete server](../examples/quotes/main.go).

```go
spec, err := openapi3.NewLoader().LoadFromFile("openapi.yaml")
if err != nil {
    return nil, err
}
if err := spec.Validate(ctx); err != nil {
    return nil, err
}
return router.TryNew(app,
    router.WithSwagger(spec),
    router.WithBearerToken(token, "/healthz", "/readyz"),
    router.WithBodyLimit(2 << 20),
    router.WithConfig(router.Config{
        Timeout: 10 * time.Second,
        QuietdownRoutes: []string{"/healthz", "/readyz"},
        HideHeaders: []string{"X-Internal-Key"},
        CORS: router.CORSConfig{
            Origins: []string{"https://app.example.org"},
            Methods: []string{"GET", "POST"},
            Headers: []string{"Content-Type", "Authorization"},
            ExposedHeaders: []string{"Location", "X-Request-ID"},
        },
    }),
)
```

## What runs for each request

This order applies to the default chain. [See how options compose](options.go) and [test the resulting HTTP behavior](service_test.go).

1. `WithMiddlewares` runs before built-ins. An early return here also bypasses authentication.
2. The router assigns `X-Request-ID`. Read it with `responder.RequestIDFromContext`. A trusted proxy can opt in to forwarding one bounded ID with `WithTrustedRequestIDs`.
3. Configuring origins enables CORS. An OPTIONS request with a nonempty Origin header ends here, before credentials or path validation. Allowed origins also get CORS headers on errors further down the chain. For other methods, a disallowed origin can still reach your application. Authenticate and authorize the request separately.
4. For requests that reach it, `WithBearerToken` protects every method and path except GET and HEAD on the exact escaped paths you listed. It removes the Authorization header before continuing.
5. Body limits apply before the OpenAPI validator reads the body. With a document, the default is one MiB. For streaming inputs the limit is enforced as the body is read. A handler that reads its own body must handle `*http.MaxBytesError`.
6. `WithSwagger` validates the operation, declared security, parameters and request body. Your application still owns response validation. GET routes accept HEAD unless an explicit HEAD operation exists. The original document stays available for rendering, including its published server URLs.
7. The standard `http.TimeoutHandler` runs before debug logging, `WithTrailingMiddlewares` and your application. Disable it for streaming or upgraded connections. Set explicit timeouts on `http.Server` for network reads and writes.

For OpenAPI operations with a JSON request body, send a single `Content-Type` header and one UTF-8 document. Each object needs distinct, case-sensitive member names. For example, `{"x":1,"\u0078":2}` returns HTTP 400 because both keys decode to `x`. This also applies inside arrays. Separate objects can reuse names. Handlers without OpenAPI validation retain their own decoding rules.

`WithConfig` replaces the full config, including the default 30-second handler timeout. Use `WithConfigMutator` to change one property. Authorization, proxy authorization, cookies and X-API-Key are always redacted by debug logging. Add custom sensitive header names to `HideHeaders`. Keep sensitive data out of paths.

## Decide which routes to protect

Validate the document once at startup. Declare the same public paths with `security: []` when the document has a global security requirement. A shared bearer token satisfies an OpenAPI HTTP bearer scheme on protected routes. The shared policy runs before the OpenAPI callback and removes `Authorization`. For application-managed bearer credentials, use `WithAuthenticationFunc` on its own and check every protected operation in your spec. For API keys, OAuth or per-user tokens, supply a `WithAuthenticationFunc` that inspects the scheme, credentials and scopes. A declared scheme without a matching authenticator fails closed. Public paths skip the shared-token check only for GET and HEAD.

Register application routes on the **inner** handler. Registering another route on the returned outer mux bypasses its middleware. A nonempty `WithMiddlewareChain` replaces the whole chain. It cannot be combined with `WithBearerToken` or a non-nil `WithAuthenticationFunc`. Prefer `WithTrailingMiddlewares` for application context and metrics. Keep application-specific errors consistent with `WithResponder`.

[Runnable example](../examples/quotes) · [Request boundary tests](service_test.go) · [Problem details](../responder/README.md)
