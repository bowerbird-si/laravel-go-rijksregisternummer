package rrn_test

import (
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// TestErrorsNeverContainTheInput: no error of the parsers names the text it
// rejected, whichever of the six errors it is, through a string or through
// bytes. Each reader gives the sentinel itself, so nothing can be appended to
// its fixed message, in the spelling of the input or in another. A number is
// personal data, and an error goes into logs.
func TestErrorsNeverContainTheInput(t *testing.T) {
	number := aNumber(t).Digits()
	yy, mm, dd, seq := number[:2], number[2:4], number[4:6], number[6:9]
	later := bornLater(number)
	for _, c := range []struct {
		name string
		text string
		want error
	}{
		{"ten digits", number[:10], rrn.ErrInvalidLength},
		{"eleven digits and a letter", number + "x", rrn.ErrInvalidLength},
		{"twelve digits", number + "0", rrn.ErrInvalidLength},
		{"the human form and a newline", human(number) + "\n", rrn.ErrInvalidLength},
		{"ten digits and a letter", number[:10] + "x", rrn.ErrInvalidCharacters},
		{"eleven x's", strings.Repeat("x", 11), rrn.ErrInvalidCharacters},
		{"eleven other letters", "abcdefghijk", rrn.ErrInvalidCharacters},
		{"a wrong check digit", wrongCheck(number), rrn.ErrInvalidChecksum},
		{"month 13", craft(yy+"13"+dd+seq, later), rrn.ErrInvalidMonth},
		{"month 99", craft(yy+"99"+dd+seq, later), rrn.ErrInvalidMonth},
		{"30 February", craft(yy+"02"+"30"+seq, later), rrn.ErrInvalidDate},
		{"31 April", craft(yy+"04"+"31"+seq, later), rrn.ErrInvalidDate},
		{"day 0", craft(yy+mm+"00"+seq, later), rrn.ErrInvalidDate},
		{"sequence 0", craft(yy+mm+dd+"000", later), rrn.ErrSequenceOutOfRange},
		{"sequence 999", craft(yy+mm+dd+"999", later), rrn.ErrSequenceOutOfRange},
	} {
		for name, call := range map[string]func(string) error{
			"Parse":         func(s string) error { _, err := rrn.Parse(s); return err },
			"ParseDigits":   func(s string) error { _, err := rrn.ParseDigits(s); return err },
			"UnmarshalText": func(s string) error { return (&rrn.Number{}).UnmarshalText([]byte(s)) },
			"Scan":          func(s string) error { return (&rrn.Number{}).Scan(s) },
			"Scan of bytes": func(s string) error { return (&rrn.Number{}).Scan([]byte(s)) },
		} {
			// The failure names the reader, the case and the sentinel, never
			// the error: an error that named its input would print it here.
			if err := call(c.text); err != c.want {
				t.Errorf("%s of a text with %s gave an error that is not %v itself", name, c.name, c.want)
			}
		}
	}
}

// TestCleanedDigitsAreInNoMessage: Parse, UnmarshalText and Scan remove the
// separators of a text before they check it, and the digits that makes are in
// no input as such. For a text with separators, with a digit missing, with a
// digit too many, with a letter for a digit, with wrong check digits, with an
// impossible month, an impossible date or a sequence out of range, the error
// is the sentinel itself, so nothing is appended to its fixed message, and
// the panic of MustParse is the fixed prefix and that message. ParseDigits
// is left out: it removes no separators. TestParseDigitsTakesDigitsOnly
// holds what it gives for a text with separators.
func TestCleanedDigitsAreInNoMessage(t *testing.T) {
	number := aNumber(t).Digits()
	yy, mm, dd, seq := number[:2], number[2:4], number[4:6], number[6:9]
	later := bornLater(number)
	for _, c := range []struct {
		name    string
		cleaned string
		want    error
	}{
		{"a digit missing", number[:10], rrn.ErrInvalidLength},
		{"a digit too many", number + "0", rrn.ErrInvalidLength},
		{"a letter for a digit", number[:5] + "x" + number[6:], rrn.ErrInvalidCharacters},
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

// TestParseDigitsTakesDigitsOnly: ParseDigits removes no separators. A text
// with separators gives rrn.ErrInvalidLength itself, a number or not, so
// nothing of the text is appended to the error.
func TestParseDigitsTakesDigitsOnly(t *testing.T) {
	number := aNumber(t).Digits()
	yy, mm, dd, seq := number[:2], number[2:4], number[4:6], number[6:9]
	later := bornLater(number)
	for _, c := range []struct {
		name    string
		cleaned string
	}{
		{"a number", number},
		{"a wrong check digit", wrongCheck(number)},
		{"an impossible month", craft(yy+"13"+dd+seq, later)},
		{"an impossible date", craft(yy+"02"+"30"+seq, later)},
		{"a sequence out of range", craft(yy+mm+dd+"000", later)},
	} {
		for _, form := range []struct {
			name string
			text func(string) string
		}{{"human", human}, {"spaced", spaced}} {
			if _, err := rrn.ParseDigits(form.text(c.cleaned)); err != rrn.ErrInvalidLength {
				t.Errorf("ParseDigits of the %s text of %s gave an error that is not rrn.ErrInvalidLength itself", form.name, c.name)
			}
		}
	}
}

// TestScanNamesTheKindNotTheValue: Scan's error for a value it cannot read
// names the kind of the value, never the value. A struct tag, a string or a
// number can hold anything. The failure names the kind only: an error that
// named its input would print it here.
func TestScanNamesTheKindNotTheValue(t *testing.T) {
	type tagged struct {
		Field int `json:"not-a-number-marker"`
	}
	var n rrn.Number
	before := n
	err := n.Scan(tagged{})
	if err == nil || err.Error() != "rrn: cannot scan a struct into Number" {
		t.Fatal("Scan of a struct did not give the error of its kind, and nothing else")
	}
	if strings.Contains(err.Error(), "not-a-number-marker") {
		t.Error("Scan's error contains the value")
	}
	if n != before {
		t.Error("Scan changed n on an error")
	}
	for _, tc := range []struct {
		kind   string
		source any
	}{
		{"int", 123}, {"int8", int8(1)}, {"int16", int16(1)}, {"int32", int32(1)}, {"int64", int64(1)},
		{"uint", uint(1)}, {"uint8", uint8(1)}, {"uint16", uint16(1)}, {"uint32", uint32(1)}, {"uint64", uint64(1)},
		{"uintptr", uintptr(1)}, {"float32", float32(1.5)}, {"float64", 1.5},
		{"complex64", complex64(1 + 2i)}, {"complex128", complex(1, 2)}, {"bool", true},
		{"slice", []int{1}}, {"map", map[string]int{}}, {"func", func() {}}, {"chan", make(chan int)}, {"ptr", &n},
	} {
		if err := (&rrn.Number{}).Scan(tc.source); err == nil || err.Error() != "rrn: cannot scan a "+tc.kind+" into Number" {
			t.Errorf("Scan of a %s did not give the error of its kind, and nothing else", tc.kind)
		}
	}
}
