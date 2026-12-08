package rrn_test

import (
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// TestErrorsNeverContainTheInput: no error of the parsers names the text it
// rejected, through a string or through bytes. A number is personal data,
// and an error goes into logs.
func TestErrorsNeverContainTheInput(t *testing.T) {
	number := aNumber(t).Digits()
	for _, text := range []string{
		number + "x", number[:10], number + "0",
		strings.Repeat("x", 11), "abcdefghijk",
		number[:2] + "." + number[2:4] + "." + number[4:6] + "-" + number[6:9] + "." + number[9:] + "\n",
	} {
		for name, call := range map[string]func(string) error{
			"Parse":         func(s string) error { _, err := rrn.Parse(s); return err },
			"ParseDigits":   func(s string) error { _, err := rrn.ParseDigits(s); return err },
			"UnmarshalText": func(s string) error { return (&rrn.Number{}).UnmarshalText([]byte(s)) },
			"Scan":          func(s string) error { return (&rrn.Number{}).Scan(s) },
			"Scan of bytes": func(s string) error { return (&rrn.Number{}).Scan([]byte(s)) },
		} {
			err := call(text)
			if err == nil {
				t.Fatalf("%s accepted a text it must reject", name)
			}
			if strings.Contains(err.Error(), text) || strings.Contains(err.Error(), number) {
				t.Errorf("%s's error message contains the input", name)
			}
		}
	}
}

// TestScanNamesTheKindNotTheValue: Scan's error for a value it cannot read
// names the kind of the value, never the value. A struct tag, a string or a
// number can hold anything.
func TestScanNamesTheKindNotTheValue(t *testing.T) {
	type tagged struct {
		Field int `json:"not-a-number-marker"`
	}
	var n rrn.Number
	before := n
	err := n.Scan(tagged{})
	if err == nil || err.Error() != "rrn: cannot scan a struct into Number" {
		t.Fatalf("Scan of a struct gave %v, want the kind and nothing else", err)
	}
	if strings.Contains(err.Error(), "not-a-number-marker") {
		t.Error("Scan's error contains the value")
	}
	if n != before {
		t.Error("Scan changed n on an error")
	}
	for _, tc := range []struct {
		source any
		kind   string
	}{{123, "int"}, {1.5, "float64"}, {true, "bool"}, {[]int{1}, "slice"}, {map[string]int{}, "map"}, {complex(1, 2), "complex128"}} {
		err := (&rrn.Number{}).Scan(tc.source)
		if err == nil || err.Error() != "rrn: cannot scan a "+tc.kind+" into Number" {
			t.Errorf("Scan of a %s gave %v", tc.kind, err)
		}
	}
}
