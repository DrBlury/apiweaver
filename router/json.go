package router

import (
	"bytes"
	"encoding/json"
	"unicode/utf8"
)

func validJSONDocument(data []byte) bool {
	// json.Valid guarantees a single document, bounded nesting, balanced
	// delimiters and complete strings. Check UTF-8 too, since decoding
	// otherwise silently replaces invalid bytes.
	if !utf8.Valid(data) || !json.Valid(data) {
		return false
	}

	// In valid JSON a colon outside a string always follows an object key.
	// Only decode keys. Walking every scalar with Decoder.Token would allocate
	// for every element of even a flat array of numbers.
	var objects []map[string]struct{}
	var quoted []byte
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case '"':
			start := i
			for i++; data[i] != '"'; i++ {
				if data[i] == '\\' {
					i++ // Skip the escaped byte, including a quote or backslash.
				}
			}
			quoted = data[start : i+1]
		case '{':
			objects = append(objects, make(map[string]struct{}))
		case '}':
			last := len(objects) - 1
			objects[last] = nil
			objects = objects[:last]
		case ':':
			if !addMember(objects[len(objects)-1], quoted) {
				return false
			}
		}
	}
	return true
}

func addMember(names map[string]struct{}, quoted []byte) bool {
	var name string
	if bytes.IndexByte(quoted, '\\') < 0 {
		name = string(quoted[1 : len(quoted)-1])
	} else if err := json.Unmarshal(quoted, &name); err != nil {
		return false
	}
	if _, exists := names[name]; exists {
		return false
	}
	names[name] = struct{}{}
	return true
}
