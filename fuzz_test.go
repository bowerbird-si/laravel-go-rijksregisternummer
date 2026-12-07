package rrn_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// FuzzParse gives every parser any input and checks four things: it does not
// panic, it answers what the oracle (oracle_test.go) says, the parsers agree
// with each other, and no error names its input.
//
// The corpus is the fixtures' inventory, made of made-up numbers, and a few
// shapes without a number. It holds nothing anybody could be assigned. Go
// writes an input that fails under testdata/fuzz, in the working tree. Such
// a file may hold a number: it gets a privacy review before it is committed,
// and the repository's scan (synthetic_test.go) reads it once it is tracked.
func FuzzParse(f *testing.F) {
	for _, text := range inventoryValues(f) {
		f.Add(text)
	}
	for _, text := range []string{
		"", ".", "-", " ", "/", ".- .-", "abcdefghijk", "\xff\xfe\xfd",
		strings.Repeat(".", 64), "٩٣٠٩١٧٠٠٣٧٧",
	} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := rrn.Parse(s)
		digits := rrn.Clean(s, rrn.Separators)
		m, errClean := rrn.ParseDigits(digits)
		_, errDigits := rrn.ParseDigits(s)
		if n != m || (err == nil) != (errClean == nil) {
			t.Fatal("Parse is not Clean with the separators removed, then ParseDigits")
		}
		if rrn.Valid(s) != (err == nil) || rrn.ValidDigits(s) != (errDigits == nil) {
			t.Fatal("Valid and ValidDigits disagree with Parse and ParseDigits")
		}
		if !sameError(err, parseError(s, true)) || !sameError(errDigits, parseError(s, false)) {
			t.Fatal("a parser's error is not the one the format asks for")
		}
		if got := rrn.Format(s); got != formatOracle(s) {
			t.Fatal("Format does not do what it documents")
		}
		if rrn.Clean(s, rrn.Separators) != cleanOracle(s, rrn.Separators) || rrn.Clean(s, rrn.NonDigits) != cleanOracle(s, rrn.NonDigits) {
			t.Fatal("Clean does not do what it documents")
		}
		if err != nil {
			if len(s) >= 6 && strings.Contains(err.Error(), s) {
				t.Fatal("an error message contains the input")
			}
			return
		}
		// A valid number reads back from both of its forms.
		if again, e := rrn.ParseDigits(n.Digits()); e != nil || again != n {
			t.Fatal("ParseDigits of Digits did not give the number back")
		}
		if human, e := rrn.Parse(n.HumanFormat()); e != nil || human != n {
			t.Fatal("Parse of HumanFormat did not give the number back")
		}
		if rrn.Format(n.Digits()) != n.HumanFormat() {
			t.Fatal("Format of Digits is not HumanFormat")
		}
		var fromText rrn.Number
		if e := fromText.UnmarshalText([]byte(s)); e != nil || fromText != n {
			t.Fatal("UnmarshalText did not give the number back")
		}
		assertNoLeak(t, fmt.Sprint(n, &n)+fmt.Sprintf("%d %c %v %x", n, n, n, n), n)
	})
}

// inventoryValues are the made-up numbers of the fixtures and the values
// derived from them, as text.
func inventoryValues(t testing.TB) []string {
	t.Helper()
	raw, err := os.ReadFile(inventoryFile)
	if err != nil {
		t.Fatalf("the inventory cannot be read (run scripts/kit parity sync): %s", errKind(err))
	}
	var inv inventory
	if err := json.Unmarshal(raw, &inv); err != nil {
		t.Fatal("the inventory cannot be decoded")
	}
	var values []string
	for _, n := range inv.Numbers {
		values = append(values, n.Value)
	}
	for _, d := range inv.Derived {
		if text, ok := d.Value.(string); ok {
			values = append(values, text)
		}
	}
	if len(values) == 0 {
		t.Fatal("the inventory has no values")
	}
	return values
}
