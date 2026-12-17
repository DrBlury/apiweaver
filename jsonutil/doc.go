// Package jsonutil wraps encoding/json. Use ValidDocument to check an input
// against the same single-document and unique-key rules as the OpenAPI router
// before decoding. Decode reads one value and can buffer bytes beyond it.
// To read a sequence of values, reuse a single [encoding/json.Decoder].
package jsonutil
