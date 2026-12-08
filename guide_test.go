package rrn_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// TestGettingStartedSnippets keeps the code of docs/getting-started.md
// compiling, section by section. The page writes numbers; the test takes the
// same ones from the inventory, by the keys the page shows.
func TestGettingStartedSnippets(t *testing.T) {
	// A number is personal data.
	n := aNumber(t)
	printed, goString := fmt.Sprint(n), fmt.Sprintf("%#v", n)
	humanForm, digits := n.HumanFormat(), n.Digits()
	if printed != "xx.xx.xx-xxx.xx" || goString != printed || humanForm == "" || digits == "" {
		t.Fatal("the privacy section's calls do not answer as the page says")
	}

	// Parse and check.
	_, errA := rrn.Parse(n.HumanFormat())
	_, errB := rrn.Parse(spaced(n.Digits()))
	_, errC := rrn.ParseDigits(n.Digits())
	if errA != nil || errB != nil || errC != nil {
		t.Fatal("the three forms do not parse")
	}

	// When a number is rejected, the error says why.
	input := wrongCheck(n.Digits())
	parsed, err := rrn.ParseDigits(input)
	switch {
	case errors.Is(err, rrn.ErrInvalidLength), errors.Is(err, rrn.ErrInvalidCharacters):
		// Not shaped like a number.
	case errors.Is(err, rrn.ErrInvalidChecksum):
		// A typing error, most likely.
	case err != nil:
		// Shaped like a number, but no number is like it.
	default:
		parsed.Kind()
	}
	if _, err := rrn.Parse(n.HumanFormat()); err != nil {
		t.Fatal("the human form of a number was not parsed")
	}

	// Read the parts: a number whose month is unknown.
	onlyYear := parseNumber(t, pick(t, keyYearOnly).Value)
	year, ok := onlyYear.BirthYear()
	_, known := onlyYear.Birthday()
	if year == 0 || !ok || known || onlyYear.IsKnownBirthday() {
		t.Fatal("a number without a month does not give its year, or knows its birthday")
	}

	// Create, with a complete birthday and with a year without a month.
	for _, key := range []string{keyBisUnknown, keyYearOnly} {
		s := pick(t, key)
		y, m, d, monthUnknown, _ := birthParts(s.Birthday)
		b := rrn.BornOn(y, time.Month(m), d)
		if monthUnknown {
			b = rrn.BornInYear(y, d)
		}
		made, err := rrn.Create(b, s.Sequence, rrn.Kind(s.Type))
		if err != nil || made.Digits() != s.Value {
			t.Fatal("Create did not give the number of a key the unit tests use")
		}
		made.HumanFormat()
	}

	// Clean and format.
	if got := rrn.Clean(n.HumanFormat(), rrn.Separators); got != n.Digits() {
		t.Fatal("Clean with Separators did not give the digits")
	}
	if got := rrn.Clean(n.Digits()[:4]+"/"+n.Digits()[4:], rrn.NonDigits); got != n.Digits() {
		t.Fatal("Clean with NonDigits did not give the digits")
	}
	var fromInput string
	parsed, err = rrn.ParseDigits(rrn.Clean(fromInput, rrn.NonDigits))
	if !errors.Is(err, rrn.ErrInvalidLength) || !parsed.IsZero() {
		t.Fatal("Clean of an empty text, then ParseDigits, did not give ErrInvalidLength and the zero value")
	}
	if got := rrn.Format(n.Digits()); got != n.HumanFormat() {
		t.Fatal("Format of the digits is not the human format")
	}

	// JSON and text.
	type Person struct {
		Number rrn.Number `json:"number"`
	}
	_ = Person{Number: n}
}
