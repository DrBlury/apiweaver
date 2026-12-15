package jsonutil_test

import (
	"fmt"
	"testing"

	"github.com/drblury/apiweaver/jsonutil"
)

func ExampleValidDocument() {
	fmt.Println(jsonutil.ValidDocument([]byte(`{"amount_cents":400}`)))
	fmt.Println(jsonutil.ValidDocument([]byte(`{"amount_cents":400,"amount_\u0063ents":120}`)))
	// Output:
	// true
	// false
}

func TestValidDocument(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  bool
	}{
		{`[{"id":1},{"id":2}]`, true},
		{`{"id":42,"other":{"id":45}}`, true},
		{`{"a":"{}:\"","b":["\\","c:d"]}`, true},
		{`{"price":4,"Price":7}`, true},
		{`{"x":{"雪":1,"\u96ea":2}}`, false},
		{`{"t":[{"a":1,"\u0061":2}]}`, false},
		{`{"x":[],"x":null}`, false},
		{"[\"\xff\"]", false},
		{`{} {}`, false},
		{`null`, true},
		{"", false},
	} {
		if jsonutil.ValidDocument([]byte(tc.input)) != tc.want {
			t.Errorf("%q: want valid=%t", tc.input, tc.want)
		}
	}
}
