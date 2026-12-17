package jsonutil

import (
	"encoding/json"
	"io"
)

// Marshal encodes a value as JSON.
func Marshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

// MarshalIndent encodes a value as indented JSON.
func MarshalIndent(v any, prefix, indent string) ([]byte, error) {
	return json.MarshalIndent(v, prefix, indent)
}

// Unmarshal reads exactly one JSON document.
func Unmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

// Encode writes a JSON value followed by a newline.
func Encode(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	return enc.Encode(v)
}

// Decode reads the first JSON value from a reader. A new [json.Decoder]
// may read past that value. Reuse a decoder for a sequence of values.
func Decode(r io.Reader, v any) error {
	dec := json.NewDecoder(r)
	return dec.Decode(v)
}
