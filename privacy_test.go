package rrn_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// TestErrorsNeverContainTheInput: no error of the parsers names the text it
// rejected, whichever of the six errors it is, through a string or through
// bytes. A number is personal data, and an error goes into logs.
func TestErrorsNeverContainTheInput(t *testing.T) {
	number := aNumber(t).Digits()
	yy, mm, dd, seq := number[:2], number[2:4], number[4:6], number[6:9]
	later := bornLater(number)
	for _, c := range []struct {
		text string
		want error
	}{
		{number[:10], rrn.ErrInvalidLength},
		{number + "x", rrn.ErrInvalidLength},
		{number + "0", rrn.ErrInvalidLength},
		{number[:2] + "." + number[2:4] + "." + number[4:6] + "-" + number[6:9] + "." + number[9:] + "\n", rrn.ErrInvalidLength},
		{number[:10] + "x", rrn.ErrInvalidCharacters},
		{strings.Repeat("x", 11), rrn.ErrInvalidCharacters},
		{"abcdefghijk", rrn.ErrInvalidCharacters},
		{wrongCheck(number), rrn.ErrInvalidChecksum},
		{craft(yy+"13"+dd+seq, later), rrn.ErrInvalidMonth},
		{craft(yy+"99"+dd+seq, later), rrn.ErrInvalidMonth},
		{craft(yy+"02"+"30"+seq, later), rrn.ErrInvalidDate},
		{craft(yy+"04"+"31"+seq, later), rrn.ErrInvalidDate},
		{craft(yy+mm+"00"+seq, later), rrn.ErrInvalidDate},
		{craft(yy+mm+dd+"000", later), rrn.ErrSequenceOutOfRange},
		{craft(yy+mm+dd+"999", later), rrn.ErrSequenceOutOfRange},
	} {
		for name, call := range map[string]func(string) error{
			"Parse":         func(s string) error { _, err := rrn.Parse(s); return err },
			"ParseDigits":   func(s string) error { _, err := rrn.ParseDigits(s); return err },
			"UnmarshalText": func(s string) error { return (&rrn.Number{}).UnmarshalText([]byte(s)) },
			"Scan":          func(s string) error { return (&rrn.Number{}).Scan(s) },
			"Scan of bytes": func(s string) error { return (&rrn.Number{}).Scan([]byte(s)) },
		} {
			err := call(c.text)
			if err == nil {
				t.Fatalf("%s accepted a text it must reject", name)
			}
			if !errors.Is(err, c.want) {
				t.Errorf("%s gave %v for a text it must refuse with %v", name, err, c.want)
			}
			if strings.Contains(err.Error(), c.text) || strings.Contains(err.Error(), number) {
				t.Errorf("%s's error message contains the input", name)
			}
		}
	}
}

// TestCleanedDigitsAreInNoMessage: Parse, UnmarshalText and Scan remove the
// separators of a text before they check it, and the digits that makes are in
// no input as such. For a text with separators, wrong in each way the
// cleaning can reach, the error is the sentinel itself, so nothing is
// appended to its fixed message, and the panic of MustParse is the fixed
// prefix and that message. ParseDigits is left out: it takes digits only, so
// a text with separators fails it before any check.
func TestCleanedDigitsAreInNoMessage(t *testing.T) {
	number := aNumber(t).Digits()
	yy, mm, dd, seq := number[:2], number[2:4], number[4:6], number[6:9]
	later := bornLater(number)
	for _, c := range []struct {
		name    string
		cleaned string
		want    error
	}{
		{"wrong check digits", wrongCheck(number), rrn.ErrInvalidChecksum},
		{"an impossible month", craft(yy+"13"+dd+seq, later), rrn.ErrInvalidMonth},
		{"an impossible date", craft(yy+"02"+"30"+seq, later), rrn.ErrInvalidDate},
		{"a sequence out of range", craft(yy+mm+dd+"000", later), rrn.ErrSequenceOutOfRange},
	} {
		for _, form := range []struct {
			name string
			text func(string) string
		}{{"human", human}, {"spaced", spaced}} {
			text := form.text(c.cleaned)
			for reader, call := range map[string]func(string) error{
				"Parse":         func(s string) error { _, err := rrn.Parse(s); return err },
				"UnmarshalText": func(s string) error { return (&rrn.Number{}).UnmarshalText([]byte(s)) },
				"Scan":          func(s string) error { return (&rrn.Number{}).Scan(s) },
				"Scan of bytes": func(s string) error { return (&rrn.Number{}).Scan([]byte(s)) },
			} {
				if err := call(text); err != c.want {
					t.Errorf("%s of a %s text with %s gave an error that is not %v itself", reader, form.name, c.name, c.want)
				}
			}
			if message := mustParsePanic(text); message != "rrn.MustParse: "+c.want.Error() {
				t.Errorf("MustParse of a %s text with %s panicked with a message that is not the fixed prefix and %v", form.name, c.name, c.want)
			}
		}
	}
}

// mustParsePanic returns the value MustParse panics with for text, as a
// string, or the empty string when it does not panic.
func mustParsePanic(text string) (message string) {
	defer func() {
		message, _ = recover().(string)
	}()
	rrn.MustParse(text)
	return ""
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
