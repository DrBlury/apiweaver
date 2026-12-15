// Package info exposes build metadata, health checks, and API documentation
// on a standard HTTP mux. Use [InfoHandler.Register] for the default routes
// or mount individual methods when paths or access controls differ.
//
// [WithSwaggerProvider] and [WithAsyncAPIProvider] enable the respective JSON
// and HTML routes. Use [WithOfflineOpenAPI] and [WithOfflineAsyncAPI] to serve
// both viewers without external assets. [WithHatchExplorer] selects Hatch's
// branding and token hint. The default Stoplight and AsyncAPI React viewers
// load third-party assets. [WithUIType] also supports Scalar, Swagger UI and
// Redoc. Custom templates receive the configured BaseURL by default.
//
// [WithReadinessChecks] and [WithLivenessChecks] run checks within one budget
// per request. See [WithProbeTimeout] and the probe package for composition.
package info
