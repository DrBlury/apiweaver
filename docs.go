// Package apiweaver provides HTTP components for net/http applications.
//
// Choose a package to get started.
//
//   - responder decodes JSON and renders results or RFC 9457 problems.
//   - router connects a validated OpenAPI document to a handler with request
//     IDs, CORS, authentication, body limits, timeouts and structured logs.
//   - info serves probes, build information and OpenAPI and AsyncAPI documents.
//   - probe checks dependencies within the caller's context.
//   - jsonutil exposes a small encoding/json adapter.
//
// The runnable examples/quotes service uses only the public packages. Start it
// with go run ./examples/quotes and open the explorer URL printed by the server.
// It listens on 127.0.0.1, choosing a free port if port 8080 is busy.
package apiweaver
